package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"saya/assessment-service/internal/domain"
	"saya/messaging"
	"time"
)

type Repository struct{ DB *sqlx.DB }

func (r Repository) Create(ctx context.Context, id, user string, signal domain.Signal) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	input, _ := json.Marshal(signal)
	result, _ := json.Marshal(domain.Build(id, "pending", signal, nil, ""))
	res, e := tx.ExecContext(ctx, "INSERT INTO assessments(id,user_id,input,result,status) VALUES($1,$2,$3,$4,'pending') ON CONFLICT DO NOTHING", id, user, string(input), string(result))
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return tx.Commit()
	}
	if signal.SelfAssessed() {
		if e = finish(ctx, tx, id, user, "completed", signal, nil, domain.SelfReport); e != nil {
			return e
		}
	}
	if !signal.SelfAssessed() || signal.ExternalConsent {
		event, _ := json.Marshal(messaging.Event{Version: 1, ID: uuid.NewString(), UserID: user, OperationID: id})
		if _, e = tx.ExecContext(ctx, "INSERT INTO outbox(id,payload) VALUES($1,$2)", uuid.NewString(), string(event)); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (r Repository) Input(ctx context.Context, id, user string) (domain.Signal, error) {
	var v domain.Signal
	var body []byte
	if e := r.DB.GetContext(ctx, &body, "SELECT input FROM assessments WHERE id=$1 AND user_id=$2", id, user); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return v, domain.ErrNotFound
		}
		return v, e
	}
	e := json.Unmarshal(body, &v)
	return v, e
}
func (r Repository) Get(ctx context.Context, id, user string) (domain.Result, error) {
	var v domain.Result
	var body []byte
	if e := r.DB.GetContext(ctx, &body, "SELECT result FROM assessments WHERE id=$1 AND user_id=$2", id, user); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return v, domain.ErrNotFound
		}
		return v, e
	}
	e := json.Unmarshal(body, &v)
	return v, e
}

// Complete stores the first outcome of a pending assessment. A self-assessed
// result is already complete and accepts external recommendations once.
func (r Repository) Complete(ctx context.Context, id, user string, codes []string, provider string, failed bool) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var input []byte
	var status, source string
	if e = tx.QueryRowContext(ctx, "SELECT input,status,COALESCE(result->>'provider','') FROM assessments WHERE id=$1 AND user_id=$2 FOR UPDATE", id, user).Scan(&input, &status, &source); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return e
	}
	var signal domain.Signal
	if e = json.Unmarshal(input, &signal); e != nil {
		return e
	}
	switch {
	case status == "pending":
		state := "completed"
		if failed {
			state, codes, provider = "failed", nil, "unavailable"
		}
		e = finish(ctx, tx, id, user, state, signal, codes, provider)
	case status == "completed" && signal.SelfAssessed() && source == domain.SelfReport && !failed && len(codes) > 0:
		e = extend(ctx, tx, id, user, signal, codes, provider)
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}

// RecoverStale finishes assessments left pending after their job was lost.
func (r Repository) RecoverStale(ctx context.Context, age time.Duration) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var rows []struct {
		ID     string `db:"id"`
		UserID string `db:"user_id"`
		Input  []byte `db:"input"`
	}
	if e = tx.SelectContext(ctx, &rows, "SELECT id,user_id,input FROM assessments WHERE status='pending' AND created_at<now()-make_interval(secs=>$1) ORDER BY created_at LIMIT 20 FOR UPDATE SKIP LOCKED", age.Seconds()); e != nil {
		return e
	}
	for _, v := range rows {
		var signal domain.Signal
		if e = json.Unmarshal(v.Input, &signal); e != nil {
			return e
		}
		state, provider := "failed", "unavailable"
		if signal.SelfAssessed() {
			state, provider = "completed", domain.SelfReport
		}
		if e = finish(ctx, tx, v.ID, v.UserID, state, signal, nil, provider); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// finish moves a pending assessment to its final state, schedules the weekly
// follow-up and queues the notification in the caller's transaction.
func finish(ctx context.Context, tx *sqlx.Tx, id, user, state string, signal domain.Signal, codes []string, provider string) error {
	result, _ := json.Marshal(domain.Build(id, state, signal, codes, provider))
	if _, e := tx.ExecContext(ctx, "UPDATE assessments SET result=$1,status=$2,completed_at=CASE WHEN $2='completed' THEN clock_timestamp() END WHERE id=$3", string(result), state, id); e != nil {
		return e
	}
	if state == "completed" && signal.SelfAssessed() {
		if _, e := tx.ExecContext(ctx, `INSERT INTO weekly_reminders(user_id,assessment_id,due_at)
    SELECT user_id,id,completed_at+interval '168 hours' FROM assessments WHERE id=$1
    ON CONFLICT(user_id) DO UPDATE SET assessment_id=excluded.assessment_id,due_at=excluded.due_at,announced=false
    WHERE (excluded.due_at,excluded.assessment_id)>(weekly_reminders.due_at,weekly_reminders.assessment_id)`, id); e != nil {
			return e
		}
	}
	return notify(ctx, tx, id, user, state)
}

// extend adds external recommendations and keeps the original completion time.
func extend(ctx context.Context, tx *sqlx.Tx, id, user string, signal domain.Signal, codes []string, provider string) error {
	result, _ := json.Marshal(domain.Build(id, "completed", signal, codes, provider))
	if _, e := tx.ExecContext(ctx, "UPDATE assessments SET result=$1 WHERE id=$2", string(result), id); e != nil {
		return e
	}
	return notify(ctx, tx, id, user, "completed")
}

func notify(ctx context.Context, tx *sqlx.Tx, id, user, state string) error {
	_, e := tx.ExecContext(ctx, "INSERT INTO notifications(id,user_id,status) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", id, user, state)
	return e
}

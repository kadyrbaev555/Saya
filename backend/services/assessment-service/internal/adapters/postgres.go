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
	if signal.SelfAssessed() {
		if e = follow(ctx, tx, user, &signal); e != nil {
			return e
		}
	}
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

// follow adds the latest comparable result of the same person to the signal.
func follow(ctx context.Context, tx *sqlx.Tx, user string, signal *domain.Signal) error {
	var row struct {
		Input    []byte `db:"input"`
		Outcomes []byte `db:"outcomes"`
	}
	e := tx.GetContext(ctx, &row, `SELECT input,`+outcomes+` FROM assessments a
 WHERE user_id=$1 AND completed_at BETWEEN now()-make_interval(secs=>$2) AND now()-make_interval(secs=>$3)
 AND input->>'source_version'=$4::int::text
 ORDER BY completed_at DESC,id DESC LIMIT 1`, user, domain.ComparableBefore.Seconds(), domain.ComparableAfter.Seconds(), signal.SourceVersion)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var previous domain.Signal
	var reported map[string]domain.Outcome
	if e = json.Unmarshal(row.Input, &previous); e != nil {
		return e
	}
	if e = json.Unmarshal(row.Outcomes, &reported); e != nil {
		return e
	}
	signal.Follow(previous, reported)
	return nil
}

// outcomes selects the reports for the assessment row aliased as a.
const outcomes = `COALESCE((SELECT jsonb_object_agg(o.topic,o.outcome) FROM need_outcomes o WHERE o.assessment_id=a.id),'{}') AS outcomes`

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
	var body, reported []byte
	if e := r.DB.QueryRowContext(ctx, "SELECT result,"+outcomes+" FROM assessments a WHERE id=$1 AND user_id=$2", id, user).Scan(&body, &reported); e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return v, domain.ErrNotFound
		}
		return v, e
	}
	if e := json.Unmarshal(body, &v); e != nil {
		return v, e
	}
	e := json.Unmarshal(reported, &v.Outcomes)
	return v, e
}

// SetOutcome is scoped to the owner of the assessment.
func (r Repository) SetOutcome(ctx context.Context, id, user, topic string, outcome domain.Outcome) error {
	if outcome == "" {
		_, e := r.DB.ExecContext(ctx, "DELETE FROM need_outcomes o USING assessments a WHERE a.id=o.assessment_id AND a.id=$1 AND a.user_id=$2 AND o.topic=$3", id, user, topic)
		return e
	}
	_, e := r.DB.ExecContext(ctx, `INSERT INTO need_outcomes(assessment_id,topic,outcome)
 SELECT id,$3,$4 FROM assessments WHERE id=$1 AND user_id=$2
 ON CONFLICT(assessment_id,topic) DO UPDATE SET outcome=excluded.outcome,recorded_at=now()`, id, user, topic, string(outcome))
	return e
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

// finish moves a pending assessment to its final state, schedules the next
// questionnaire and queues the notification in the caller's transaction.
func finish(ctx context.Context, tx *sqlx.Tx, id, user, state string, signal domain.Signal, codes []string, provider string) error {
	built := domain.Build(id, state, signal, codes, provider)
	result, _ := json.Marshal(built)
	if _, e := tx.ExecContext(ctx, "UPDATE assessments SET result=$1,status=$2,completed_at=CASE WHEN $2='completed' THEN clock_timestamp() END WHERE id=$3", string(result), state, id); e != nil {
		return e
	}
	if state == "completed" && signal.SelfAssessed() {
		if e := schedule(ctx, tx, id, built.FollowUp()); e != nil {
			return e
		}
	}
	return notify(ctx, tx, id, user, state)
}

// schedule sets the next questionnaire unless a later result already did.
func schedule(ctx context.Context, tx *sqlx.Tx, id string, after time.Duration) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO weekly_reminders(user_id,assessment_id,due_at)
    SELECT user_id,id,completed_at+make_interval(secs=>$2) FROM assessments WHERE id=$1
    ON CONFLICT(user_id) DO UPDATE SET assessment_id=excluded.assessment_id,due_at=excluded.due_at,announced=false
    WHERE (SELECT (n.completed_at,n.id)>(p.completed_at,p.id) FROM assessments n,assessments p
    WHERE n.id=excluded.assessment_id AND p.id=weekly_reminders.assessment_id)`, id, after.Seconds())
	return e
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

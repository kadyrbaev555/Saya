package adapters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"saya/assessment-service/internal/domain"
	pb "saya/contracts/workflow/v1"
)

func (r Repository) Export(ctx context.Context, user string) (domain.Export, error) {
	v := domain.Export{Results: []domain.Saved{}, Appeals: []domain.SavedAppeal{}}
	rows, e := r.DB.QueryContext(ctx, "SELECT created_at,completed_at,result,"+outcomes+" FROM assessments a WHERE user_id=$1 ORDER BY created_at,id", user)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.Saved
		var result, reported []byte
		if e = rows.Scan(&item.CreatedAt, &item.CompletedAt, &result, &reported); e != nil {
			return v, e
		}
		if e = json.Unmarshal(result, &item.Result); e != nil {
			return v, e
		}
		if e = json.Unmarshal(reported, &item.Outcomes); e != nil {
			return v, e
		}
		v.Results = append(v.Results, item)
	}
	if e = rows.Err(); e != nil {
		return v, e
	}
	rows.Close()
	if e = r.DB.SelectContext(ctx, &v.Appeals, "SELECT description,state FROM appeals WHERE user_id=$1", user); e != nil {
		return v, e
	}
	e = r.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM payout_bindings WHERE user_id=$1 AND card_token IS NOT NULL),(SELECT count(*) FROM push_devices WHERE user_id=$1)", user).Scan(&v.CardLinked, &v.PushDevices)
	return v, e
}

// Delete succeeds when the result is already gone, so a caller can repeat it.
func (r Repository) Delete(ctx context.Context, id, user string) error {
	return r.transaction(ctx, func(tx *sqlx.Tx) error { return remove(ctx, tx, user, []string{id}) })
}

// Erase deletes every result. With account it also deletes what is linked to
// the person apart from results.
func (r Repository) Erase(ctx context.Context, user string, account bool) error {
	return r.transaction(ctx, func(tx *sqlx.Tx) error {
		var ids []string
		if e := tx.SelectContext(ctx, &ids, "SELECT id FROM assessments WHERE user_id=$1", user); e != nil {
			return e
		}
		if e := remove(ctx, tx, user, ids); e != nil || !account {
			return e
		}
		for _, query := range []string{
			"DELETE FROM push_devices WHERE user_id=$1",
			"DELETE FROM payout_bindings WHERE user_id=$1",
			// A paid donation must still reach the card, so the payment record
			// stays without a link to the person.
			"UPDATE test_donations SET user_id='" + uuid.Nil.String() + "' WHERE user_id=$1",
		} {
			if _, e := tx.ExecContext(ctx, query, user); e != nil {
				return e
			}
		}
		return nil
	})
}

// Purge deletes results whose retention period is over and payment data that is
// no longer needed.
func (r Repository) Purge(ctx context.Context, age time.Duration) error {
	var owners []struct {
		User string         `db:"user_id"`
		IDs  pq.StringArray `db:"ids"`
	}
	if e := r.DB.SelectContext(ctx, &owners, "SELECT user_id,array_agg(id::text) AS ids FROM assessments WHERE created_at<now()-make_interval(secs=>$1) GROUP BY user_id LIMIT 100", age.Seconds()); e != nil {
		return e
	}
	for _, v := range owners {
		if e := r.transaction(ctx, func(tx *sqlx.Tx) error { return remove(ctx, tx, v.User, v.IDs) }); e != nil {
			return e
		}
	}
	return r.transaction(ctx, func(tx *sqlx.Tx) error {
		if _, e := tx.ExecContext(ctx, "UPDATE test_donations SET recipient_token='' WHERE recipient_token<>'' AND (payout_state IN ('paid','declined') OR NOT succeeded)"); e != nil {
			return e
		}
		// payout_due keeps the creation time until a payment arrives.
		_, e := tx.ExecContext(ctx, "DELETE FROM test_donations WHERE provider_id IS NULL AND payout_due<now()-interval '30 days'")
		return e
	})
}

func (r Repository) transaction(ctx context.Context, fn func(*sqlx.Tx) error) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}

// remove deletes results of one person with everything derived from them and
// moves the reminder to the latest remaining result.
func remove(ctx context.Context, tx *sqlx.Tx, user string, ids []string) error {
	list := pq.Array(ids)
	// An appeal that is no longer eligible goes too: deleting the newer result
	// must not publish it again.
	if _, e := tx.ExecContext(ctx, `DELETE FROM appeals a USING assessments s
 WHERE a.user_id=$1 AND s.user_id=$1 AND s.id::text=ANY($2)
 AND (a.assessment_id=s.id OR NOT EXISTS (SELECT 1 FROM eligible_appeals e WHERE e.id=a.id))`, user, list); e != nil {
		return e
	}
	for _, query := range []string{
		"DELETE FROM notifications WHERE user_id=$1 AND id::text=ANY($2)",
		"DELETE FROM outbox WHERE payload->>'user_id'=$1 AND payload->>'operation_id'=ANY($2)",
	} {
		if _, e := tx.ExecContext(ctx, query, user, list); e != nil {
			return e
		}
	}
	reminder, e := tx.ExecContext(ctx, "DELETE FROM weekly_reminders WHERE user_id=$1 AND assessment_id::text=ANY($2)", user, list)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM assessments WHERE user_id=$1 AND id::text=ANY($2)", user, list); e != nil {
		return e
	}
	if n, e := reminder.RowsAffected(); e != nil || n == 0 {
		return e
	}
	var id string
	var body []byte
	e = tx.QueryRowContext(ctx, `SELECT id,result FROM assessments WHERE user_id=$1 AND completed_at IS NOT NULL
 AND result->>'version' IN ('2','3') ORDER BY completed_at DESC,id DESC LIMIT 1`, user).Scan(&id, &body)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	var latest domain.Result
	if e = json.Unmarshal(body, &latest); e != nil {
		return e
	}
	return schedule(ctx, tx, id, latest.FollowUp())
}

func (s Source) Delete(ctx context.Context, id, user string) error {
	_, e := s.Client.Delete(ctx, &pb.OwnedID{Id: id, UserId: user})
	return e
}
func (s Source) Erase(ctx context.Context, user string) error {
	_, e := s.Client.Erase(ctx, &pb.Owner{UserId: user})
	return e
}

func (s Server) Export(ctx context.Context, in *pb.Owner) (*pb.PersonalData, error) {
	v, e := s.Service.Repo.Export(ctx, in.UserId)
	if e != nil {
		return nil, status.Error(codes.Internal, "export failed")
	}
	body, e := json.Marshal(v)
	if e != nil {
		return nil, status.Error(codes.Internal, "export failed")
	}
	return &pb.PersonalData{Json: body}, nil
}
func (s Server) Delete(ctx context.Context, in *pb.OwnedID) (*pb.Empty, error) {
	if uuid.Validate(in.Id) != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid result")
	}
	if e := s.Service.Delete(ctx, in.Id, in.UserId); e != nil {
		return nil, status.Error(codes.Unavailable, "deletion unavailable")
	}
	return &pb.Empty{}, nil
}
func (s Server) Erase(ctx context.Context, in *pb.EraseRequest) (*pb.Empty, error) {
	if uuid.Validate(in.UserId) != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid owner")
	}
	if e := s.Service.Erase(ctx, in.UserId, in.Account); e != nil {
		return nil, status.Error(codes.Unavailable, "deletion unavailable")
	}
	return &pb.Empty{}, nil
}

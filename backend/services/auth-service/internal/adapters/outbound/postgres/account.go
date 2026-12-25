package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"saya/auth-service/internal/domain"
)

func (r Repository) Profile(ctx context.Context, id string) (v domain.Profile, e error) {
	e = r.DB.GetContext(ctx, &v, "SELECT email,COALESCE(full_name,'') AS full_name,COALESCE(phone,'') AS phone,role,created_at FROM users WHERE id=$1", id)
	return
}

// DeleteAccount removes the user and every session, and queues the erasure in
// other services in the same transaction.
func (r Repository) DeleteAccount(ctx context.Context, id string) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// The same lock guards bootstrap-admin.
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(734219)"); e != nil {
		return e
	}
	var last bool
	e = tx.GetContext(ctx, &last, "SELECT role='ADMIN' AND NOT EXISTS(SELECT 1 FROM users o WHERE o.role='ADMIN' AND o.id<>u.id) FROM users u WHERE id=$1 FOR UPDATE", id)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if last {
		return domain.ErrLastAdmin
	}
	for _, query := range []string{
		"SELECT 1 FROM sessions WHERE user_id=$1 FOR UPDATE",
		"DELETE FROM refresh_tokens WHERE session_id IN (SELECT id FROM sessions WHERE user_id=$1)",
		"DELETE FROM sessions WHERE user_id=$1",
		"DELETE FROM pending_registrations WHERE email=(SELECT email FROM users WHERE id=$1)",
		"DELETE FROM users WHERE id=$1",
		"INSERT INTO account_erasures(user_id) VALUES($1)",
	} {
		if _, e = tx.ExecContext(ctx, query, id); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// EraseDue handles one deleted account. The row stays until an erasure succeeds
// later than repeatAfter since the request.
func (r Repository) EraseDue(ctx context.Context, repeatAfter time.Duration, erase func(context.Context, string) error) error {
	tx, e := r.DB.BeginTxx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id string
	var final bool
	e = tx.QueryRowContext(ctx, `SELECT user_id,requested_at<=now()-make_interval(secs=>$1) FROM account_erasures
 WHERE next_attempt<=now() ORDER BY next_attempt LIMIT 1 FOR UPDATE SKIP LOCKED`, repeatAfter.Seconds()).Scan(&id, &final)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	failure := erase(call, id)
	cancel()
	switch {
	case failure != nil:
		_, e = tx.ExecContext(ctx, "UPDATE account_erasures SET next_attempt=now()+interval '30 seconds' WHERE user_id=$1", id)
	case final:
		_, e = tx.ExecContext(ctx, "DELETE FROM account_erasures WHERE user_id=$1", id)
	default:
		_, e = tx.ExecContext(ctx, "UPDATE account_erasures SET next_attempt=requested_at+make_interval(secs=>$2) WHERE user_id=$1", id, repeatAfter.Seconds())
	}
	if e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return failure
}

// Purge deletes unfinished registrations and sessions that can no longer be used.
func (r Repository) Purge(ctx context.Context) error {
	for _, query := range []string{
		"DELETE FROM pending_registrations WHERE expires_at<=now()",
		"DELETE FROM refresh_tokens WHERE session_id IN (SELECT id FROM sessions WHERE expires_at<=now())",
		"DELETE FROM sessions s WHERE expires_at<=now() AND NOT EXISTS (SELECT 1 FROM refresh_tokens t WHERE t.session_id=s.id)",
	} {
		if _, e := r.DB.ExecContext(ctx, query); e != nil {
			return e
		}
	}
	return nil
}

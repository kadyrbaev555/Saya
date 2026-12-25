package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"saya/auth-service/internal/adapters/outbound/password"
	"saya/auth-service/internal/application"
	"saya/auth-service/internal/domain"
)

type eraserStub struct {
	users []string
	err   error
}

func (s *eraserStub) Erase(_ context.Context, user string) error {
	s.users = append(s.users, user)
	return s.err
}

func TestAccountDeletionIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required; use isolated migrated database")
	}
	db, e := sqlx.Connect("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	r, ctx := Repository{DB: db}, context.Background()
	hasher, e := password.New(65536, 1, 1)
	if e != nil {
		t.Fatal(e)
	}
	hash, e := hasher.Hash("correct password")
	if e != nil {
		t.Fatal(e)
	}
	u, e := r.Create(ctx, uuid.NewString()+"@example.test", hash)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DELETE FROM account_erasures WHERE user_id=$1", u.ID)
	token := uuid.NewString()
	if e = r.NewSession(ctx, u.ID, token); e != nil {
		t.Fatal(e)
	}
	eraser := &eraserStub{err: errors.New("injected failure")}
	accounts := application.Accounts{Repo: r, Store: r, Password: hasher, Eraser: eraser}
	if v, e := r.Profile(ctx, u.ID); e != nil || v.Email != u.Email {
		t.Fatal("profile", e)
	}
	if e = accounts.Delete(ctx, u.ID, "wrong password"); !errors.Is(e, domain.ErrPassword) {
		t.Fatal("deleted without the password", e)
	}
	if e = accounts.Delete(ctx, u.ID, "correct password"); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Get(ctx, u.ID); e == nil {
		t.Fatal("user kept")
	}
	if _, e = r.Rotate(ctx, token, uuid.NewString()); !errors.Is(e, domain.ErrCredentials) {
		t.Fatal("session kept", e)
	}

	// Only this account is due; other rows of a shared database wait.
	run := func(query string) {
		t.Helper()
		if _, e := db.Exec("UPDATE account_erasures SET "+query+" WHERE user_id=$1", u.ID); e != nil {
			t.Fatal(e)
		}
	}
	due := func() (wait time.Duration, left bool) {
		t.Helper()
		var seconds []float64
		if e := db.Select(&seconds, "SELECT extract(epoch FROM next_attempt-now()) FROM account_erasures WHERE user_id=$1", u.ID); e != nil {
			t.Fatal(e)
		}
		if len(seconds) == 0 {
			return 0, false
		}
		return time.Duration(seconds[0] * float64(time.Second)), true
	}
	run("next_attempt='-infinity'")
	if e = accounts.EraseDue(ctx); e == nil {
		t.Fatal("failure hidden")
	}
	if wait, left := due(); !left || wait < 20*time.Second || wait > 40*time.Second {
		t.Fatal("no retry after a failure", wait, left)
	}
	eraser.err = nil
	run("next_attempt='-infinity'")
	if e = accounts.EraseDue(ctx); e != nil {
		t.Fatal(e)
	}
	if wait, left := due(); !left || wait < 15*time.Minute {
		t.Fatal("no second erasure after tokens expire", wait, left)
	}
	run("requested_at=now()-interval '21 minutes',next_attempt='-infinity'")
	if e = accounts.EraseDue(ctx); e != nil {
		t.Fatal(e)
	}
	if _, left := due(); left || len(eraser.users) != 3 || eraser.users[2] != u.ID {
		t.Fatal("erasure not finished", eraser.users)
	}
}

func TestLastAdministratorIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required; use isolated migrated database")
	}
	db, e := sqlx.Connect("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	r, ctx := Repository{DB: db}, context.Background()
	var admins int
	if e = db.Get(&admins, "SELECT count(*) FROM users WHERE role='ADMIN'"); e != nil {
		t.Fatal(e)
	}
	if admins > 0 {
		t.Skip("the database already has an administrator")
	}
	u, e := r.Create(ctx, uuid.NewString()+"@example.test", "hash")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DELETE FROM users WHERE id=$1", u.ID)
	if _, e = db.Exec("UPDATE users SET role='ADMIN' WHERE id=$1", u.ID); e != nil {
		t.Fatal(e)
	}
	if e = r.DeleteAccount(ctx, u.ID); !errors.Is(e, domain.ErrLastAdmin) {
		t.Fatal("last administrator deleted", e)
	}
}

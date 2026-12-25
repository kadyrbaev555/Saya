package adapters

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"os"
	pb "saya/contracts/workflow/v1"
	"saya/survey-service/internal/application"
	"saya/survey-service/internal/domain"
	"strings"
	"testing"
)

func TestWeeklySubmissionPersistence(t *testing.T) {
	dsn := os.Getenv("TEST_SURVEY_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_SURVEY_DATABASE_URL required")
	}
	db, e := sqlx.Connect("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = db.Exec("CREATE SCHEMA " + schema); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	if _, e = db.Exec("SET search_path TO " + schema); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile("../../migrations/00001_survey.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(strings.Split(string(raw), "-- +goose Down")[0]); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	r := Repository{DB: db}
	s := domain.Submission{UserID: uuid.NewString(), QuestionnaireID: "saya-week", Version: 2, Consent: true, IdempotencyKey: uuid.NewString(), Ratings: map[string]int32{"housing": 0}, Summary: "Confirmed"}
	id, e := r.Save(ctx, s)
	if e != nil {
		t.Fatal(e)
	}
	other := uuid.NewString()
	if latest, e := r.Latest(ctx, other); e != nil || latest != "" {
		t.Fatal("foreign latest")
	}
	if _, e = r.Input(ctx, id, other); !errors.Is(e, domain.ErrNotFound) {
		t.Fatal("foreign input")
	}
	if latest, e := r.Latest(ctx, s.UserID); e != nil || latest != id {
		t.Fatal("missing latest")
	}
	if repeat, e := r.Save(ctx, s); e != nil || repeat != id {
		t.Fatal("duplicate operation")
	}
	s.Summary = "changed"
	if _, e = r.Save(ctx, s); !errors.Is(e, domain.ErrInvalid) {
		t.Fatal("idempotency conflict missed")
	}
	saved, e := r.Input(ctx, id, s.UserID)
	if e != nil || saved.Summary != "Confirmed" {
		t.Fatal("persisted summary changed")
	}

	count := func(table string) (n int) {
		t.Helper()
		if e := db.Get(&n, "SELECT count(*) FROM "+table); e != nil {
			t.Fatal(e)
		}
		return
	}
	items, e := r.Export(ctx, s.UserID)
	if e != nil || len(items) != 1 || !strings.Contains(string(items[0].Answers), "Confirmed") || strings.Contains(string(items[0].Answers), s.IdempotencyKey) {
		t.Fatal("export", items, e)
	}
	if items, e = r.Export(ctx, other); e != nil || len(items) != 0 {
		t.Fatal("foreign export")
	}
	if e = r.Delete(ctx, id, other); e != nil || count("submissions") != 1 {
		t.Fatal("foreign deletion", e)
	}
	for range 2 {
		if e = r.Delete(ctx, id, s.UserID); e != nil || count("submissions")+count("outbox") != 0 {
			t.Fatal("deletion", e)
		}
	}
	server := Server{Service: application.Service{Repo: r}}
	if _, e = server.Input(ctx, &pb.OwnedID{Id: id, UserId: s.UserID}); status.Code(e) != codes.NotFound {
		t.Fatal("missing submission", e)
	}
	if _, e = server.Input(ctx, &pb.OwnedID{Id: "broken", UserId: s.UserID}); status.Code(e) != codes.Internal {
		t.Fatal("a storage error must not look like a deletion", e)
	}
	for _, user := range []string{s.UserID, s.UserID, other} {
		s.UserID, s.IdempotencyKey = user, uuid.NewString()
		if _, e = r.Save(ctx, s); e != nil {
			t.Fatal(e)
		}
	}
	if e = r.Purge(ctx, domain.Retention); e != nil || count("submissions") != 3 {
		t.Fatal("fresh answers purged", e)
	}
	if e = r.Erase(ctx, other); e != nil || count("submissions") != 2 || count("outbox") != 2 {
		t.Fatal("erase", e)
	}
	if _, e = db.Exec("UPDATE submissions SET created_at=now()-interval '366 days' WHERE id=(SELECT id FROM submissions LIMIT 1)"); e != nil {
		t.Fatal(e)
	}
	if e = r.Purge(ctx, domain.Retention); e != nil || count("submissions") != 1 {
		t.Fatal("old answers kept", e)
	}
}

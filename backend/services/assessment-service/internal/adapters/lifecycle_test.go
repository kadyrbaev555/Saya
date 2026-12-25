package adapters

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"saya/assessment-service/internal/application"
	"saya/assessment-service/internal/domain"
)

func checkLifecycle(t *testing.T, r Repository) {
	ctx := context.Background()
	count := func(query string, args ...any) (n int) {
		t.Helper()
		if e := r.DB.Get(&n, "SELECT count(*) FROM "+query, args...); e != nil {
			t.Fatal(e)
		}
		return
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, e := r.DB.Exec(query, args...); e != nil {
			t.Fatal(e)
		}
	}
	create := func(user string, days int, needs ...string) string {
		t.Helper()
		id := uuid.NewString()
		signal := domain.Signal{SourceVersion: 2, Needs: needs, Ratings: map[string]int32{"expenses": 0}, ExternalConsent: true}
		if e := r.Create(ctx, id, user, signal); e != nil {
			t.Fatal(e)
		}
		exec("UPDATE assessments SET completed_at=completed_at-make_interval(days=>$2) WHERE id=$1", id, days)
		return id
	}
	user, other := uuid.NewString(), uuid.NewString()
	foreign := create(other, 0)
	first := create(user, 2, "financial")
	appeals := application.AppealService{Store: r}
	if e := appeals.Submit(ctx, user, first, "public text", true); e != nil {
		t.Fatal(e)
	}
	exec("UPDATE appeals SET state='published' WHERE user_id=$1", user)
	second := create(user, 0)
	if e := r.SetOutcome(ctx, first, user, "expenses", "helped"); e != nil {
		t.Fatal(e)
	}
	published := func() int { return count("eligible_appeals WHERE user_id=$1 AND state='published'", user) }
	if published() != 0 {
		t.Fatal("expired appeal is public")
	}
	saved, e := r.Export(ctx, user)
	if e != nil || len(saved.Results) != 2 || len(saved.Appeals) != 1 || saved.Results[0].Outcomes["expenses"] != "helped" || saved.CardLinked {
		t.Fatal("export", saved, e)
	}

	if e = r.Delete(ctx, second, other); e != nil || count("assessments WHERE user_id=$1", user) != 2 {
		t.Fatal("foreign deletion", e)
	}
	for range 2 {
		if e = r.Delete(ctx, second, user); e != nil {
			t.Fatal(e)
		}
	}
	if count("assessments WHERE user_id=$1", user) != 1 || count("notifications WHERE id=$1", second) != 0 || count("outbox WHERE payload->>'operation_id'=$1", second) != 0 {
		t.Fatal("deleted result left traces")
	}
	if published() != 0 {
		t.Fatal("deletion published an expired appeal again")
	}
	if count("weekly_reminders w JOIN assessments a ON a.id=w.assessment_id WHERE a.id=$1 AND w.due_at-a.completed_at IN (interval '3 days',interval '7 days',interval '168 hours',interval '72 hours')", first) != 1 {
		t.Fatal("reminder was not moved to the remaining result")
	}

	// A paid donation survives the account without a link to the person.
	order := uuid.NewString()
	exec("INSERT INTO push_devices(token,user_id) VALUES($1,$2)", uuid.NewString(), user)
	exec("INSERT INTO payout_bindings(id,user_id,pending_id,card_token) VALUES($1,$2,$3,'token')", uuid.NewString(), user, uuid.NewString())
	exec("INSERT INTO test_donations(id,user_id,appeal_id,recipient_id,recipient_token,amount,succeeded) VALUES($1,$2,$3,$4,'token',500,true)", order, user, uuid.NewString(), uuid.NewString())
	if e = r.Erase(ctx, user, false); e != nil || count("assessments WHERE user_id=$1", user) != 0 || count("push_devices WHERE user_id=$1", user) != 1 {
		t.Fatal("erasing surveys", e)
	}
	create(user, 0)
	for range 2 {
		if e = r.Erase(ctx, user, true); e != nil {
			t.Fatal(e)
		}
	}
	for _, table := range []string{"assessments", "appeals", "weekly_reminders", "notifications", "push_devices", "payout_bindings", "test_donations"} {
		if count(table+" WHERE user_id=$1", user) != 0 {
			t.Fatal("personal data left in", table)
		}
	}
	if count("outbox WHERE payload->>'user_id'=$1", user) != 0 || count("test_donations WHERE id=$1 AND recipient_token='token'", order) != 1 {
		t.Fatal("queued job or payout")
	}
	exec("UPDATE test_donations SET payout_state='paid' WHERE id=$1", order)
	if e = r.Purge(ctx, domain.Retention); e != nil || count("test_donations WHERE id=$1 AND recipient_token=''", order) != 1 || count("assessments WHERE id=$1", foreign) != 1 {
		t.Fatal("purge", e)
	}
	exec("UPDATE assessments SET created_at=now()-interval '366 days' WHERE id=$1", foreign)
	if e = r.Purge(ctx, domain.Retention); e != nil || count("assessments WHERE id=$1", foreign) != 0 {
		t.Fatal("old result kept", e)
	}
}

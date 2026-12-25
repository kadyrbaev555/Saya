package adapters

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"saya/assessment-service/internal/domain"
)

func checkSelfAssessment(t *testing.T, r Repository) {
	t.Helper()
	ctx := context.Background()
	jobs := func(id string) (n int) {
		if e := r.DB.Get(&n, "SELECT count(*) FROM outbox WHERE payload->>'operation_id'=$1", id); e != nil {
			t.Fatal(e)
		}
		return n
	}
	expect := func(id, user, status, provider string, recommendations int) {
		t.Helper()
		v, e := r.Get(ctx, id, user)
		if e != nil || v.Status != status || v.Provider != provider || len(v.Recommendations) != recommendations {
			t.Fatalf("unexpected result: %+v %v", v, e)
		}
	}
	complete := func(id, user string, codes []string, provider string, failed bool) {
		t.Helper()
		if e := r.Complete(ctx, id, user, codes, provider, failed); e != nil {
			t.Fatal(e)
		}
	}

	local, user := uuid.NewString(), uuid.NewString()
	signal := domain.Signal{SourceVersion: 2, Ratings: map[string]int32{"housing": 0}}
	if e := r.Create(ctx, local, user, signal); e != nil {
		t.Fatal(e)
	}
	expect(local, user, "completed", domain.SelfReport, 0)
	if v, e := r.Get(ctx, local, user); e != nil || v.RulesVersion != domain.RulesVersion || len(v.Needs) != 6 || v.Needs[0].Topic != "housing" || v.Needs[0].Level != domain.LevelNow {
		t.Fatalf("needs were not stored: %+v %v", v, e)
	}
	if jobs(local) != 0 {
		t.Fatal("AI job queued without external consent")
	}

	external, owner := uuid.NewString(), uuid.NewString()
	signal.ExternalConsent = true
	if e := r.Create(ctx, external, owner, signal); e != nil {
		t.Fatal(e)
	}
	if jobs(external) != 1 {
		t.Fatal("AI job missing")
	}
	var before, after time.Time
	if e := r.DB.Get(&before, "SELECT completed_at FROM assessments WHERE id=$1", external); e != nil {
		t.Fatal(e)
	}
	complete(external, owner, nil, "unavailable", true)
	expect(external, owner, "completed", domain.SelfReport, 0)
	complete(external, owner, []string{"choose_safe_device"}, "gemini", false)
	complete(external, owner, []string{"consider_trusted_contact", "choose_safe_device"}, "gemini", false)
	expect(external, owner, "completed", "gemini", 1)
	if e := r.DB.Get(&after, "SELECT completed_at FROM assessments WHERE id=$1", external); e != nil || !after.Equal(before) {
		t.Fatal("recommendations moved the completion time", e)
	}

	// Rows written before this rule, or whose job reached the dead letter queue.
	stale := func(version int32, age string) (string, string) {
		id, user := uuid.NewString(), uuid.NewString()
		if _, e := r.DB.Exec(`INSERT INTO assessments(id,user_id,input,result,status,created_at)
 VALUES($1,$2,jsonb_build_object('source_version',$3::int),'{}','pending',now()-$4::interval)`, id, user, version, age); e != nil {
			t.Fatal(e)
		}
		return id, user
	}
	weekly, weeklyUser := stale(2, "11 minutes")
	demo, demoUser := stale(1, "11 minutes")
	fresh, _ := stale(1, "1 minute")
	for i := 0; i < 2; i++ {
		if e := r.RecoverStale(ctx, 10*time.Minute); e != nil {
			t.Fatal(e)
		}
	}
	expect(weekly, weeklyUser, "completed", domain.SelfReport, 0)
	expect(demo, demoUser, "failed", "unavailable", 0)
	var status string
	if e := r.DB.Get(&status, "SELECT status FROM assessments WHERE id=$1", fresh); e != nil || status != "pending" {
		t.Fatal("recent job was interrupted", e)
	}
	var due bool
	if e := r.DB.Get(&due, "SELECT due_at>now()+interval '167 hours' FROM weekly_reminders WHERE user_id=$1", weeklyUser); e != nil || !due {
		t.Fatal("recovered result has no follow-up", e)
	}
}

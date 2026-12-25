package adapters

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"saya/assessment-service/internal/domain"
)

func checkDynamics(t *testing.T, r Repository) {
	t.Helper()
	ctx, user := context.Background(), uuid.NewString()
	save := func(housing int32) string {
		t.Helper()
		id := uuid.NewString()
		if e := r.Create(ctx, id, user, domain.Signal{SourceVersion: 3, Ratings: map[string]int32{"housing": housing, "work": 4}}); e != nil {
			t.Fatal(e)
		}
		return id
	}
	age := func(id, interval string) {
		t.Helper()
		if _, e := r.DB.Exec("UPDATE assessments SET completed_at=now()-$2::interval WHERE id=$1", id, interval); e != nil {
			t.Fatal(e)
		}
	}
	housing := func(id string) (domain.Need, domain.Result) {
		t.Helper()
		v, e := r.Get(ctx, id, user)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range v.Needs {
			if n.Topic == "housing" {
				return n, v
			}
		}
		t.Fatal("housing missing")
		return domain.Need{}, v
	}
	due := func(id string, days int) {
		t.Helper()
		var ok bool
		if e := r.DB.Get(&ok, `SELECT w.assessment_id=$1 AND w.due_at=a.completed_at+make_interval(days=>$2)
 FROM weekly_reminders w JOIN assessments a ON a.id=$1 WHERE w.user_id=$3`, id, days, user); e != nil || !ok {
			t.Fatal("unexpected follow-up", days, e)
		}
	}

	first := save(4)
	due(first, 7)
	// A correction on the same day is not a trend, yet it reschedules the follow-up.
	second := save(0)
	if n, _ := housing(second); n.Trend != "" {
		t.Fatal("same-day correction became a trend", n)
	}
	due(second, 3)
	age(first, "8 days")
	age(second, "7 days")

	for _, o := range []domain.Outcome{domain.OutcomeHelped, domain.OutcomeNoHelp} {
		if e := r.SetOutcome(ctx, second, user, "housing", o); e != nil {
			t.Fatal(e)
		}
	}
	if e := r.SetOutcome(ctx, second, uuid.NewString(), "work", domain.OutcomeHelped); e != nil {
		t.Fatal(e)
	}
	if e := r.SetOutcome(ctx, second, uuid.NewString(), "housing", ""); e != nil {
		t.Fatal(e)
	}
	if _, v := housing(second); len(v.Outcomes) != 1 || v.Outcomes["housing"] != domain.OutcomeNoHelp {
		t.Fatal("outcome or ownership", v.Outcomes)
	}
	third := save(0)
	n, v := housing(third)
	if x := v.Explain(n); len(n.Reasons) != 3 || n.Reasons[1] != "persists" || n.Reasons[2] != "not_helped" || x.FirstStep == "" {
		t.Fatal("previous result ignored", n)
	}
	due(third, 7)
	h, e := r.History(ctx, user, "")
	if e != nil || len(h.Entries) != 3 || h.Entries[1].Result.Outcomes["housing"] != domain.OutcomeNoHelp || len(h.Entries[0].Result.Outcomes) != 0 {
		t.Fatal("history outcomes", e)
	}
	if e = r.SetOutcome(ctx, second, user, "housing", ""); e != nil {
		t.Fatal(e)
	}
	if _, v = housing(second); len(v.Outcomes) != 0 {
		t.Fatal("outcome was not removed")
	}

	// Results that are too old say nothing about the change.
	for _, id := range []string{first, second, third} {
		age(id, "40 days")
	}
	if n, _ = housing(save(2)); n.Trend != "" {
		t.Fatal("old result was compared", n)
	}
}

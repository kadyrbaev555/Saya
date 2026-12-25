package domain

import (
	"slices"
	"testing"
)

func ratings(housing, expenses, daily, connection, work int32) map[string]int32 {
	return map[string]int32{"housing": housing, "expenses": expenses, "daily": daily, "connection": connection, "work": work}
}

// week builds the result of the last answer in a sequence of weeks.
func week(outcomes map[string]Outcome, weeks ...Signal) Result {
	current := weeks[len(weeks)-1]
	for i := range weeks {
		weeks[i].SourceVersion = 3
	}
	current.SourceVersion = 3
	if len(weeks) > 1 {
		current.Follow(weeks[len(weeks)-2], outcomes)
	}
	return Build("id", "completed", current, nil, SelfReport)
}

func find(t *testing.T, r Result, topic string) Need {
	t.Helper()
	for _, n := range r.Needs {
		if n.Topic == topic {
			return n
		}
	}
	t.Fatal("topic missing", topic)
	return Need{}
}

func TestSequencesOfWeeks(t *testing.T) {
	calm := ratings(4, 4, 4, 4, 4)
	unsafe, safe := true, false
	for _, v := range []struct {
		name     string
		weeks    []Signal
		topic    string
		level    Level
		trend    Trend
		persists bool
		soon     bool
	}{
		{"first calm week", []Signal{{Ratings: calm}}, "housing", LevelSupported, "", false, false},
		{"first urgent week", []Signal{{Ratings: ratings(0, 4, 4, 4, 4)}}, "housing", LevelNow, "", false, true},
		{"slow decline", []Signal{{Ratings: calm}, {Ratings: ratings(4, 4, 4, 4, 2)}}, "work", LevelPlan, TrendWorse, false, false},
		{"sharp decline", []Signal{{Ratings: calm}, {Ratings: ratings(4, 4, 1, 4, 4)}}, "daily", LevelWeek, TrendWorse, false, true},
		{"long crisis keeps the pace", []Signal{{Ratings: ratings(0, 4, 4, 4, 4)}, {Ratings: ratings(0, 4, 4, 4, 4)}}, "housing", LevelNow, "", true, false},
		{"recovery", []Signal{{Ratings: ratings(0, 4, 4, 4, 4)}, {Ratings: ratings(3, 4, 4, 4, 4)}}, "housing", LevelSupported, TrendBetter, false, false},
		{"small improvement stays urgent", []Signal{{Ratings: ratings(0, 4, 4, 4, 4)}, {Ratings: ratings(1, 4, 4, 4, 4)}}, "housing", LevelWeek, TrendBetter, false, false},
		{"topic was skipped", []Signal{{Ratings: map[string]int32{"work": 4}}, {Ratings: ratings(4, 4, 4, 1, 4)}}, "connection", LevelWeek, "", false, false},
		{"topic is skipped now", []Signal{{Ratings: calm}, {Ratings: map[string]int32{"work": 4}}}, "housing", LevelUnknown, "", false, false},
		{"request is not a decline", []Signal{{Ratings: calm}, {Ratings: calm, Needs: []string{"jobs"}}}, "work", LevelPlan, "", false, false},
		{"new deadline", []Signal{{Ratings: calm}, {Ratings: calm, Urgency: map[string]Urgency{"housing": UrgencyToday}}}, "housing", LevelNow, TrendWorse, false, true},
		{"home became unsafe", []Signal{{Ratings: calm, UnsafeAtHome: &safe}, {Ratings: calm, UnsafeAtHome: &unsafe}}, "safety", LevelNow, TrendWorse, false, true},
	} {
		r := week(nil, v.weeks...)
		n := find(t, r, v.topic)
		if n.Level != v.level || n.Trend != v.trend || slices.Contains(n.Reasons, "persists") != v.persists || (r.FollowUp() == soonFollowUp) != v.soon {
			t.Errorf("%s: %+v, next in %s", v.name, n, r.FollowUp())
		}
		if len(r.Explain(n).Reasons) != len(n.Reasons) {
			t.Errorf("%s: reason without text %v", v.name, n.Reasons)
		}
	}
}

func TestDeclineLeadsOnlyItsLevel(t *testing.T) {
	before := Signal{Ratings: ratings(1, 1, 4, 4, 4)}
	now := Signal{Ratings: ratings(1, 0, 4, 4, 1)}
	order := func(s Signal) (out []string) {
		for _, n := range week(nil, before, s).Needs[:3] {
			out = append(out, n.Topic)
		}
		return out
	}
	if got := order(now); !slices.Equal(got, []string{"expenses", "work", "housing"}) {
		t.Fatal("unexpected order", got)
	}
	now.Priority = "housing"
	if got := order(now); !slices.Equal(got, []string{"expenses", "housing", "work"}) {
		t.Fatal("the person's own priority must stay first", got)
	}
}

func TestUnhelpfulStepIsReplaced(t *testing.T) {
	low := Signal{Ratings: ratings(1, 1, 1, 1, 1)}
	reported := map[string]Outcome{}
	for _, v := range topics {
		reported[v.id] = OutcomeNoHelp
	}
	first, second := week(nil, low), week(reported, low, low)
	for _, v := range topics {
		x, y := first.Explain(find(t, first, v.id)), second.Explain(find(t, second, v.id))
		if x.FirstStep == y.FirstStep || y.FirstStep == "" || !slices.Contains(y.Reasons, reasonTexts["not_helped"]) {
			t.Fatal("the same step was offered again", v.id)
		}
	}
	reported["work"] = OutcomePartly
	if r := week(reported, low, low); slices.Contains(find(t, r, "work").Reasons, "not_helped") {
		t.Fatal("partly helpful step was dropped")
	}
	if r := week(reported, low, Signal{Ratings: ratings(4, 4, 4, 4, 4)}); len(find(t, r, "housing").Reasons) != 0 {
		t.Fatal("solved need still mentions the previous help")
	}
}

func TestDifferentQuestionnairesAreNotCompared(t *testing.T) {
	s := Signal{SourceVersion: 3, Ratings: ratings(0, 0, 0, 0, 0)}
	if s.Follow(Signal{SourceVersion: 2, Ratings: ratings(4, 4, 4, 4, 4)}, nil); s.Previous != nil {
		t.Fatal("versions were compared")
	}
}

func TestOutcomeIsAcceptedOnlyForSuggestedHelp(t *testing.T) {
	unsafe := true
	r := week(nil, Signal{Ratings: map[string]int32{"housing": 1, "work": 4}, UnsafeAtHome: &unsafe})
	for _, v := range []struct {
		topic   string
		outcome Outcome
		ok      bool
	}{
		{"housing", OutcomeHelped, true}, {"housing", "", true}, {"housing", "great", false},
		{"work", OutcomeHelped, false}, {"daily", OutcomeHelped, false},
		{"safety", OutcomeHelped, false}, {"other", OutcomeHelped, false},
	} {
		if r.AcceptsOutcome(v.topic, v.outcome) != v.ok {
			t.Fatal("unexpected decision", v)
		}
	}
	r.Status = "pending"
	if r.AcceptsOutcome("housing", OutcomeHelped) {
		t.Fatal("unfinished result accepted a report")
	}
}

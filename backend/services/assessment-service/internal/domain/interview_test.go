package domain

import (
	"slices"
	"testing"
)

func TestInterviewAssessment(t *testing.T) {
	in := Signal{SourceVersion: 2, Ratings: map[string]int32{"housing": 1, "expenses": 1, "work": 2, "connection": 3, "daily": 3}, Summary: "Confirmed", Needs: []string{"psychologist"}, ImmediateThreat: true}
	r := Build("id", "completed", in, nil, "self-report")
	if r.Percentage == nil || *r.Percentage != 50 || r.Summary != "Confirmed" || !slices.Equal(r.Directions, []string{"emergency", "housing", "social", "psychologist"}) {
		t.Fatalf("unexpected result: %+v", r)
	}
	delete(in.Ratings, "daily")
	if Build("id", "completed", in, nil, "self-report").Percentage != nil {
		t.Fatal("partial scale acquired a percentage")
	}
}

func TestSafetyComesFirst(t *testing.T) {
	unsafe := true
	in := Signal{SourceVersion: 2, Needs: []string{"jobs"}, ImmediateThreat: true, UnsafeAtHome: &unsafe}
	for _, status := range []string{"pending", "completed"} {
		r := Build("id", status, in, []string{"choose_safe_device"}, SelfReport)
		if !slices.Equal(r.Directions, []string{"emergency", "safety", "jobs"}) || len(r.Recommendations) != 2 || r.Recommendations[0] != threatAdvice {
			t.Fatalf("safety guidance missing in %s: %+v", status, r)
		}
	}
	in.ImmediateThreat = false
	r := Build("id", "completed", in, nil, SelfReport)
	if !slices.Equal(r.Directions, []string{"safety", "jobs"}) || len(r.Recommendations) != 0 {
		t.Fatalf("unexpected emergency guidance: %+v", r)
	}
}

package domain

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type vignette struct {
	ID        int              `json:"id"`
	Situation string           `json:"situation"`
	Answers   Answers          `json:"answers"`
	Expected  map[string]Level `json:"expected"`
}

func loadVignettes(t *testing.T) []vignette {
	t.Helper()
	body, e := os.ReadFile("testdata/vignettes.json")
	if e != nil {
		t.Fatal(e)
	}
	var cases []vignette
	if e = json.Unmarshal(body, &cases); e != nil || len(cases) == 0 {
		t.Fatal("vignettes unavailable", e)
	}
	for _, v := range cases {
		if len(v.Expected) != len(topics)+1 {
			t.Fatal("incomplete expectation", v.ID)
		}
	}
	return cases
}

// legacy reproduces the threshold rule used before RulesVersion 1. It had no
// levels: a flagged topic counts as "week", an unflagged rated one as "supported".
func legacy(a Answers) []Need {
	level := map[string]Level{}
	for _, topic := range []string{"housing", "expenses", "work", "connection", "daily"} {
		level[topic] = LevelUnknown
		if _, ok := a.Ratings[topic]; ok {
			level[topic] = LevelSupported
		}
	}
	order := []string{}
	flag := func(topic string) {
		level[topic] = LevelWeek
		if !slices.Contains(order, topic) {
			order = append(order, topic)
		}
	}
	for _, need := range a.Needs {
		flag(requests[need])
	}
	for _, topic := range []string{"housing", "work", "connection"} {
		if v, ok := a.Ratings[topic]; ok && v <= 1 {
			flag(topic)
		}
	}
	out := []Need{safetyNeed(a)}
	for _, topic := range order {
		out = append(out, Need{Topic: topic, Level: level[topic]})
		delete(level, topic)
	}
	for topic, l := range level {
		out = append(out, Need{Topic: topic, Level: l})
	}
	return out
}

type quality struct {
	now, missedNow, urgent, missedUrgent, calm, falseAlarms, top, topMatched int
	kappa                                                                    float64
	missed, alarms                                                           []int
}

func urgentLevel(l Level) bool { return l == LevelNow || l == LevelWeek }

func measure(cases []vignette, evaluate func(Answers) []Need) quality {
	var q quality
	const n = 4
	var seen [n][n]float64
	var total float64
	for _, v := range cases {
		needs := evaluate(v.Answers)
		best := LevelUnknown
		for _, want := range v.Expected {
			best = best.raise(want)
		}
		if urgentLevel(best) {
			q.top++
			first := slices.IndexFunc(needs, func(n Need) bool { return urgentLevel(n.Level) })
			if first >= 0 && v.Expected[needs[first].Topic] == best {
				q.topMatched++
			}
		}
		for _, need := range needs {
			want, got := v.Expected[need.Topic], need.Level
			if want == LevelNow {
				q.now++
				if got != LevelNow {
					q.missedNow++
				}
			}
			if urgentLevel(want) {
				q.urgent++
				if !urgentLevel(got) {
					q.missedUrgent++
					q.missed = append(q.missed, v.ID)
				}
			} else {
				q.calm++
				if urgentLevel(got) {
					q.falseAlarms++
					q.alarms = append(q.alarms, v.ID)
				}
			}
			if want == LevelUnknown {
				continue
			}
			// No action is offered for an unknown topic, as for a supported one.
			if got == LevelUnknown {
				got = LevelSupported
			}
			seen[want.rank()][got.rank()]++
			total++
		}
	}
	var observed, expected float64
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			var row, column float64
			for k := 0; k < n; k++ {
				row += seen[i][k]
				column += seen[k][j]
			}
			weight := float64((i - j) * (i - j))
			observed += weight * seen[i][j]
			expected += weight * row * column / total
		}
	}
	q.kappa = 1 - observed/expected
	return q
}

// currentSurvey drops the facts that questionnaire version 2 does not ask.
func currentSurvey(a Answers) []Need {
	a.Urgency, a.Support = nil, nil
	return Evaluate(a)
}

func TestVignettes(t *testing.T) {
	cases := loadVignettes(t)
	before, current, full := measure(cases, legacy), measure(cases, currentSurvey), measure(cases, Evaluate)
	for _, v := range []struct {
		name string
		q    quality
	}{{"legacy", before}, {"rules, survey 2", current}, {"rules, urgency asked", full}} {
		q := v.q
		t.Logf("%-24s missed now %d/%d, missed urgent %d/%d %v, false alarms %d/%d %v, top need %d/%d, kappa %.3f",
			v.name, q.missedNow, q.now, q.missedUrgent, q.urgent, q.missed, q.falseAlarms, q.calm, q.alarms, q.topMatched, q.top, q.kappa)
	}
	for _, q := range []quality{current, full} {
		if q.missedNow > before.missedNow || q.missedUrgent > before.missedUrgent || q.kappa < before.kappa {
			t.Fatal("rules are worse than the previous algorithm")
		}
	}
}

func levelOf(a Answers, topic string) Level {
	for _, n := range Evaluate(a) {
		if n.Topic == topic {
			return n.Level
		}
	}
	return ""
}

// A worse rating, a closer deadline or a request must never lower a level.
func TestLevelsAreMonotonic(t *testing.T) {
	urgencies := []Urgency{UrgencyLater, "", UrgencyWeek, UrgencyToday}
	for _, topic := range topics {
		for u, urgency := range urgencies {
			for value := int32(0); value <= 4; value++ {
				a := Answers{Ratings: map[string]int32{topic.id: value}, Urgency: map[string]Urgency{topic.id: urgency}}
				level := levelOf(a, topic.id)
				if value > 0 {
					worse := Answers{Ratings: map[string]int32{topic.id: value - 1}, Urgency: a.Urgency}
					if levelOf(worse, topic.id).rank() > level.rank() {
						t.Fatal("worse rating lowered the level", topic.id, value, urgency)
					}
				}
				if u+1 < len(urgencies) {
					sooner := Answers{Ratings: a.Ratings, Urgency: map[string]Urgency{topic.id: urgencies[u+1]}}
					if levelOf(sooner, topic.id).rank() > level.rank() {
						t.Fatal("closer deadline lowered the level", topic.id, value, urgency)
					}
				}
				for request, target := range requests {
					a.Needs = []string{request}
					if target == topic.id && levelOf(a, topic.id).rank() > level.rank() {
						t.Fatal("request lowered the level", topic.id, value)
					}
				}
			}
		}
	}
}

func TestCriticalNeedIsNotAveraged(t *testing.T) {
	a := Answers{Ratings: map[string]int32{"housing": 0, "expenses": 4, "work": 4, "connection": 4, "daily": 4}}
	needs := Evaluate(a)
	if needs[0].Topic != "housing" || needs[0].Level != LevelNow || needs[len(needs)-1].Topic != topicSafety || needs[len(needs)-1].Level != LevelUnknown {
		t.Fatalf("unexpected order: %+v", needs)
	}
	for _, n := range Evaluate(Answers{}) {
		if n.Level != LevelUnknown {
			t.Fatal("skipped topic was graded", n)
		}
	}
}

func TestDirectionsKeepFinancialHelpExplicit(t *testing.T) {
	a := Answers{Ratings: map[string]int32{"expenses": 0, "daily": 1, "work": 2}}
	if d := Directions(a, Evaluate(a)); !slices.Equal(d, []string{"social", "psychologist"}) {
		t.Fatal("unexpected directions", d)
	}
	a.Needs = []string{"jobs", "financial"}
	if d := Directions(a, Evaluate(a)); !slices.Equal(d, []string{"financial", "social", "psychologist", "jobs"}) {
		t.Fatal("unexpected directions", d)
	}
}

func TestChosenPriorityIsNeverIgnored(t *testing.T) {
	a := Answers{Priority: "work"}
	needs := Evaluate(a)
	if n := needs[0]; n.Topic != "work" || n.Level != LevelPlan || !slices.Contains(n.Reasons, "priority") {
		t.Fatal("a priority without a rating is lost", needs)
	}
	if got := Directions(a, needs); !slices.Equal(got, []string{"jobs"}) {
		t.Fatal("no help for the priority", got)
	}
	a.Ratings = map[string]int32{"work": 4, "housing": 1}
	if needs = Evaluate(a); needs[0].Topic != "housing" || needs[1].Topic != "work" || needs[1].Level != LevelPlan {
		t.Fatal("a priority must not overtake an urgent need", needs)
	}
	// Choosing a priority is not a worse situation.
	signal := Signal{SourceVersion: 3, Ratings: map[string]int32{"work": 4}, Priority: "work"}
	signal.Follow(Signal{SourceVersion: 3, Ratings: map[string]int32{"work": 4}}, nil)
	if n := Evaluate(signal.answers())[0]; n.Topic != "work" || n.Trend != "" {
		t.Fatal("priority counted as a change", n)
	}
}

func TestPriorityLeadsItsLevelOnly(t *testing.T) {
	a := Answers{Ratings: map[string]int32{"housing": 0, "daily": 1, "work": 1}, Priority: "work"}
	needs := Evaluate(a)
	if needs[0].Topic != "housing" || needs[1].Topic != "work" || needs[2].Topic != "daily" {
		t.Fatalf("unexpected order: %+v", needs)
	}
}

func TestVersion3ResultIsExplained(t *testing.T) {
	in := Signal{SourceVersion: 3, Ratings: map[string]int32{"housing": 1, "expenses": 1, "work": 2, "connection": 4, "daily": 4}, Needs: []string{"financial"}, Urgency: map[string]Urgency{"housing": UrgencyToday}, Support: map[string]bool{"housing": false}}
	r := Build("id", "completed", in, nil, SelfReport)
	if r.Version != 3 || r.Percentage != nil || len(r.Needs) != 6 {
		t.Fatalf("unexpected result: %+v", r)
	}
	x := r.Explain(r.Needs[0])
	if r.Needs[0].Topic != "housing" || len(x.Reasons) != 3 || x.FirstStep == "" || x.Direction != "housing" {
		t.Fatalf("housing is not explained: %+v", x)
	}
	if x = r.Explain(r.Needs[1]); x.Direction != "financial" {
		t.Fatalf("requested help is not offered: %+v", x)
	}
	for _, n := range r.Needs[3:] {
		if x = r.Explain(n); x.FirstStep != "" || x.Direction != "" {
			t.Fatalf("needless action: %+v", n)
		}
	}
}

func TestEveryReasonAndStepHasText(t *testing.T) {
	for _, v := range loadVignettes(t) {
		r := Result{Needs: Evaluate(v.Answers)}
		for _, n := range r.Needs {
			x := r.Explain(n)
			if len(x.Reasons) != len(n.Reasons) || (n.Level.rank() <= LevelPlan.rank()) != (x.FirstStep != "") {
				t.Fatalf("vignette %d: %+v %+v", v.ID, n, x)
			}
		}
	}
}

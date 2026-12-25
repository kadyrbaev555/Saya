package domain

import "slices"

// RulesVersion identifies the rules stored with every result. Change it with
// any rule so that results from different rules are never compared silently.
//
// 1: ratings, requests, safety and urgency. 2: the chosen priority leads its level.
// 3: the change since the previous result. 4: the chosen priority is at least planned.
const RulesVersion = 4

type Level string

const (
	LevelNow       Level = "now"
	LevelWeek      Level = "week"
	LevelPlan      Level = "plan"
	LevelSupported Level = "supported"
	LevelUnknown   Level = "unknown"
)

type Urgency string

const (
	UrgencyToday Urgency = "today"
	UrgencyWeek  Urgency = "week"
	UrgencyLater Urgency = "later"
)

// Need is the level of one topic with the codes that explain it.
type Need struct {
	Topic   string   `json:"topic"`
	Level   Level    `json:"level"`
	Reasons []string `json:"reasons,omitempty"`
	Trend   Trend    `json:"trend,omitempty"`
}

// Answers holds only what the person stated. Absent values mean no answer.
type Answers struct {
	Ratings         map[string]int32   `json:"ratings"`
	Needs           []string           `json:"needs"`
	ImmediateThreat bool               `json:"immediate_threat"`
	UnsafeAtHome    *bool              `json:"unsafe_at_home"`
	Urgency         map[string]Urgency `json:"urgency"`
	Support         map[string]bool    `json:"support"`
	Priority        string             `json:"priority"`
	Previous        *Previous          `json:"previous"`
}

const topicSafety = "safety"

// topics are listed by precedence among needs of the same level.
var topics = []struct {
	id, direction string
	// basic needs left entirely unmet cannot wait for a week.
	basic bool
}{
	{"housing", "housing", true},
	{"expenses", "social", true},
	{"daily", "psychologist", false},
	{"connection", "social", false},
	{"work", "jobs", false},
}

// requests maps a chosen kind of help to the topic it belongs to.
var requests = map[string]string{"housing": "housing", "financial": "expenses", "psychologist": "daily", "social": "connection", "jobs": "work"}

var levelOrder = []Level{LevelNow, LevelWeek, LevelPlan, LevelSupported, LevelUnknown}

func (l Level) rank() int { return slices.Index(levelOrder, l) }

// raise returns the more urgent level. Unknown gives way to any known level.
func (l Level) raise(to Level) Level {
	if to.rank() < l.rank() {
		return to
	}
	return l
}

// Evaluate grades every topic on its own, so a critical need is never averaged
// away. The result is ordered by level, then by the chosen priority, a
// worse situation than before, request, rating and precedence.
func Evaluate(a Answers) []Need {
	needs := []Need{safetyNeed(a)}
	requested := map[string]bool{}
	for _, need := range a.Needs {
		requested[requests[need]] = true
	}
	for _, t := range topics {
		n := topicNeed(a, t.id, t.basic, requested[t.id])
		if t.id == a.Priority {
			// Choosing what to solve first is a request even without a rating.
			n.Level = n.Level.raise(LevelPlan)
			n.Reasons = append(n.Reasons, "priority")
		}
		needs = append(needs, n)
	}
	if a.Previous != nil {
		levels := statedLevels(a)
		for i, n := range needs {
			needs[i] = n.compare(levels[n.Topic], *a.Previous)
		}
	}
	slices.SortStableFunc(needs, func(x, y Need) int {
		if d := x.Level.rank() - y.Level.rank(); d != 0 {
			return d
		}
		if x.Topic == topicSafety {
			return -1
		}
		if y.Topic == topicSafety {
			return 1
		}
		if (x.Topic == a.Priority) != (y.Topic == a.Priority) {
			if x.Topic == a.Priority {
				return -1
			}
			return 1
		}
		if (x.Trend == TrendWorse) != (y.Trend == TrendWorse) {
			if x.Trend == TrendWorse {
				return -1
			}
			return 1
		}
		if requested[x.Topic] != requested[y.Topic] {
			if requested[x.Topic] {
				return -1
			}
			return 1
		}
		return int(rating(a, x.Topic) - rating(a, y.Topic))
	})
	return needs
}

func rating(a Answers, topic string) int32 {
	if v, ok := a.Ratings[topic]; ok {
		return v
	}
	return 4
}

func safetyNeed(a Answers) Need {
	n := Need{Topic: topicSafety, Level: LevelUnknown}
	if a.UnsafeAtHome != nil && !*a.UnsafeAtHome {
		n.Level = LevelSupported
	}
	if a.UnsafeAtHome != nil && *a.UnsafeAtHome {
		n.Level = LevelNow
		n.Reasons = append(n.Reasons, "unsafe_at_home")
	}
	if a.ImmediateThreat {
		n.Level = LevelNow
		n.Reasons = append([]string{"immediate_threat"}, n.Reasons...)
	}
	return n
}

func topicNeed(a Answers, topic string, basic, requested bool) Need {
	n := Need{Topic: topic, Level: LevelUnknown}
	value, rated := a.Ratings[topic]
	urgency := a.Urgency[topic]
	if rated {
		switch {
		case value == 0 && basic:
			n.Level = LevelNow
		case value <= 1:
			n.Level = LevelWeek
		case value == 2:
			n.Level = LevelPlan
		default:
			n.Level = LevelSupported
		}
		if value <= 2 {
			n.Reasons = append(n.Reasons, []string{"rating_unmet", "rating_low", "rating_partial"}[value])
		}
	}
	switch urgency {
	case UrgencyToday:
		n.Level = LevelNow
		n.Reasons = append(n.Reasons, "urgent_today")
	case UrgencyWeek:
		n.Level = n.Level.raise(LevelWeek)
		n.Reasons = append(n.Reasons, "urgent_week")
	case UrgencyLater:
		// Time in hand lowers a need by one step and never dismisses it.
		if n.Level == LevelNow {
			n.Level = LevelWeek
		} else if rated && value == 1 {
			n.Level = LevelPlan
		}
		n.Reasons = append(n.Reasons, "can_wait")
	}
	if requested {
		n.Level = n.Level.raise(LevelPlan)
		n.Reasons = append(n.Reasons, "requested")
	}
	if support, ok := a.Support[topic]; ok && !support && n.Level.rank() <= LevelPlan.rank() {
		n.Reasons = append(n.Reasons, "no_support")
	}
	return n
}

// Directions lists the kinds of help for urgent, requested and chosen needs in order.
// Financial help is public fundraising and needs a separate explicit request.
func Directions(a Answers, needs []Need) []string {
	var out []string
	add := func(direction string) {
		if !slices.Contains(out, direction) {
			out = append(out, direction)
		}
	}
	for _, n := range needs {
		if n.Topic == topicSafety {
			if slices.Contains(n.Reasons, "immediate_threat") {
				add("emergency")
			}
			if slices.Contains(n.Reasons, "unsafe_at_home") {
				add("safety")
			}
			continue
		}
		for _, request := range a.Needs {
			if requests[request] == n.Topic {
				add(request)
			}
		}
		if n.Level != LevelNow && n.Level != LevelWeek && n.Topic != a.Priority {
			continue
		}
		for _, t := range topics {
			if t.id == n.Topic {
				add(t.direction)
			}
		}
	}
	return out
}

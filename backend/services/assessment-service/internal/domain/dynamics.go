package domain

import (
	"slices"
	"time"
)

// Trend tells how a topic changed since the previous comparable result.
type Trend string

const (
	TrendWorse  Trend = "worse"
	TrendBetter Trend = "better"
)

// Outcome is the owner's own report on the help suggested for a topic.
type Outcome string

const (
	OutcomeHelped   Outcome = "helped"
	OutcomePartly   Outcome = "partly"
	OutcomeNoHelp   Outcome = "no_help"
	OutcomeNotTried Outcome = "not_tried"
)

func (o Outcome) valid() bool {
	return o == OutcomeHelped || o == OutcomePartly || o == OutcomeNoHelp || o == OutcomeNotTried
}

// A result is compared with one from this period. A closer one is usually a
// correction, and an older one says little about the change.
const (
	ComparableAfter  = 48 * time.Hour
	ComparableBefore = 28 * 24 * time.Hour
)

const (
	weeklyFollowUp = 7 * 24 * time.Hour
	soonFollowUp   = 3 * 24 * time.Hour
)

// Previous is what the earlier result contributes to the next one. Levels are
// recalculated by the current rules, so a change of rules is not a trend.
type Previous struct {
	Levels   map[string]Level `json:"levels"`
	Unhelped []string         `json:"unhelped,omitempty"`
}

// Follow remembers the previous result. Questionnaires of different versions
// ask in different words and are not compared.
func (s *Signal) Follow(previous Signal, outcomes map[string]Outcome) {
	if !s.SelfAssessed() || previous.SourceVersion != s.SourceVersion {
		return
	}
	s.Previous = &Previous{Levels: statedLevels(previous.answers())}
	for _, t := range topics {
		if outcomes[t.id] == OutcomeNoHelp {
			s.Previous.Unhelped = append(s.Previous.Unhelped, t.id)
		}
	}
}

// statedLevels ignores requests: asking for help is not a worse situation.
func statedLevels(a Answers) map[string]Level {
	levels := map[string]Level{topicSafety: safetyNeed(a).Level}
	for _, t := range topics {
		levels[t.id] = topicNeed(a, t.id, t.basic, false).Level
	}
	return levels
}

// compare adds the change since the previous result. The level itself always
// comes from the current answers.
func (n Need) compare(level Level, previous Previous) Need {
	was, ok := previous.Levels[n.Topic]
	if ok && was != LevelUnknown && level != LevelUnknown {
		switch d := level.rank() - was.rank(); {
		case d < 0:
			n.Trend = TrendWorse
			n.Reasons = append(n.Reasons, "worsened")
		case d > 0:
			n.Trend = TrendBetter
		case level.rank() <= LevelWeek.rank():
			n.Reasons = append(n.Reasons, "persists")
		}
	}
	if n.Level.rank() <= LevelPlan.rank() && slices.Contains(previous.Unhelped, n.Topic) {
		n.Reasons = append(n.Reasons, "not_helped")
	}
	return n
}

// FollowUp is the time until the next questionnaire. A new or growing urgent
// need brings it closer; a long-lasting one keeps the weekly pace.
func (r Result) FollowUp() time.Duration {
	for _, n := range r.Needs {
		if n.Level == LevelNow && !slices.Contains(n.Reasons, "persists") || n.Level == LevelWeek && n.Trend == TrendWorse {
			return soonFollowUp
		}
	}
	return weeklyFollowUp
}

// AcceptsOutcome reports whether help was suggested for the topic. Safety is
// left out: such a record is a risk on a shared account.
func (r Result) AcceptsOutcome(topic string, outcome Outcome) bool {
	if r.Status != "completed" || outcome != "" && !outcome.valid() {
		return false
	}
	for _, n := range r.Needs {
		if n.Topic == topic && topic != topicSafety {
			return r.Explain(n).FirstStep != ""
		}
	}
	return false
}

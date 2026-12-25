package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Kinds of findings. None of them can lower the urgency of a need.
const (
	SignalToday      = "today"
	SignalWeek       = "week"
	SignalDifficulty = "difficulty"
	SignalDanger     = "danger"
	SignalSelfHarm   = "self_harm"
)

const maxSignals = 8

// TextSignal is a suggestion for the person to confirm, never a decision.
type TextSignal struct {
	Topic string `json:"topic"`
	Kind  string `json:"kind"`
	Quote string `json:"quote"`
}

// Interview is the part of an unsaved interview needed to read its text.
type Interview struct {
	Responses map[string]string
	Ratings   map[string]int32
	Urgency   map[string]string
}
type TextReader interface {
	Read(context.Context, map[string]string) ([]TextSignal, error)
}

var ErrSignalsInput = errors.New("invalid text analysis request")
var ErrSignalsUnavailable = errors.New("text analysis unavailable")

var ratedTopics = map[string]bool{"housing": true, "expenses": true, "work": true, "connection": true, "daily": true}

func (a InterviewAssistant) Signals(ctx context.Context, in Interview, consent bool) ([]TextSignal, error) {
	if !consent || !in.valid() {
		return nil, ErrSignalsInput
	}
	if a.Reader == nil {
		return nil, ErrSignalsUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	found, err := a.Reader.Read(ctx, in.Responses)
	if err != nil {
		return nil, ErrSignalsUnavailable
	}
	return in.confirmable(found), nil
}

func (in Interview) valid() bool {
	if len(in.Responses) == 0 {
		return false
	}
	for topic, text := range in.Responses {
		if (!ratedTopics[topic] && topic != "priority") || strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 800 {
			return false
		}
	}
	for topic, value := range in.Ratings {
		if !ratedTopics[topic] || value < 0 || value > 4 {
			return false
		}
	}
	for topic, value := range in.Urgency {
		if !ratedTopics[topic] || (value != "today" && value != "week" && value != "later") {
			return false
		}
	}
	return true
}

// confirmable keeps findings that quote the person literally and add urgency to
// what they already stated. Everything else the model returns is dropped.
func (in Interview) confirmable(found []TextSignal) []TextSignal {
	texts := make([]string, 0, len(in.Responses))
	for _, text := range in.Responses {
		texts = append(texts, normalize(text))
	}
	quoted := func(quote string) bool {
		quote = normalize(quote)
		if n := utf8.RuneCountInString(quote); n < 3 || n > 300 {
			return false
		}
		for _, text := range texts {
			if strings.Contains(text, quote) {
				return true
			}
		}
		return false
	}
	best := map[string]TextSignal{}
	order := []string{}
	for _, s := range found {
		s.Quote = strings.TrimSpace(s.Quote)
		key := s.Topic
		switch s.Kind {
		case SignalDanger:
			s.Topic, key = "safety", s.Kind
		case SignalSelfHarm:
			s.Topic, key = "daily", s.Kind
		default:
			if !ratedTopics[s.Topic] || !in.raises(s) {
				continue
			}
		}
		if !quoted(s.Quote) {
			continue
		}
		previous, ok := best[key]
		if !ok {
			order = append(order, key)
		}
		if !ok || weight(s.Kind) > weight(previous.Kind) {
			best[key] = s
		}
	}
	out := []TextSignal{}
	for _, first := range []bool{true, false} {
		for _, key := range order {
			if s := best[key]; (weight(s.Kind) == 0) == first && len(out) < maxSignals {
				out = append(out, s)
			}
		}
	}
	return out
}

// weight compares findings within a topic; safety findings are kept apart.
func weight(kind string) int {
	return map[string]int{SignalDifficulty: 1, SignalWeek: 2, SignalToday: 3}[kind]
}

func (in Interview) raises(s TextSignal) bool {
	current := in.Urgency[s.Topic]
	switch s.Kind {
	case SignalToday:
		return current != "today"
	case SignalWeek:
		return current != "today" && current != "week"
	case SignalDifficulty:
		rating, rated := in.Ratings[s.Topic]
		return (!rated || rating > 2) && (current == "" || current == "later")
	}
	return false
}

func normalize(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(strings.ToLower(text), "ё", "е")), " ")
}

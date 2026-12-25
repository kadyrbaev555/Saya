package application

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type readerStub struct {
	calls int
	found []TextSignal
	err   error
}

func (r *readerStub) Read(context.Context, map[string]string) ([]TextSignal, error) {
	r.calls++
	return r.found, r.err
}

func TestSignalsRequireConsentAndValidText(t *testing.T) {
	r := &readerStub{}
	s := InterviewAssistant{Reader: r}
	text := map[string]string{"daily": "Устаю"}
	for _, in := range []struct {
		interview Interview
		consent   bool
	}{
		{Interview{Responses: text}, false},
		{Interview{}, true},
		{Interview{Responses: map[string]string{"other": "Текст"}}, true},
		{Interview{Responses: map[string]string{"daily": " "}}, true},
		{Interview{Responses: text, Ratings: map[string]int32{"daily": 5}}, true},
		{Interview{Responses: text, Urgency: map[string]string{"daily": "never"}}, true},
	} {
		if _, e := s.Signals(context.Background(), in.interview, in.consent); e != ErrSignalsInput {
			t.Fatal("invalid request accepted", in)
		}
	}
	if r.calls != 0 {
		t.Fatal("text left the service without a valid request")
	}
	if _, e := (InterviewAssistant{}).Signals(context.Background(), Interview{Responses: text}, true); e != ErrSignalsUnavailable {
		t.Fatal("disabled analysis accepted text")
	}
	r.err = errors.New("injected")
	if _, e := s.Signals(context.Background(), Interview{Responses: text}, true); e != ErrSignalsUnavailable {
		t.Fatal("provider failure hidden")
	}
}

func TestSignalsKeepOnlyQuotedUrgency(t *testing.T) {
	in := Interview{
		Responses: map[string]string{"housing": "Завтра суд о  выселении.", "daily": "Всё тяжело, не хочу жить", "work": "Задержали зарплату", "connection": "Муж ударил меня"},
		Ratings:   map[string]int32{"housing": 3, "work": 1, "expenses": 4},
		Urgency:   map[string]string{"expenses": "today", "work": "week"},
	}
	r := &readerStub{found: []TextSignal{
		{"housing", SignalDifficulty, "суд о выселении"},
		{"housing", SignalToday, "завтра СУД о выселении"},
		{"expenses", SignalToday, "Задержали зарплату"}, // already stated
		{"expenses", SignalWeek, "Задержали зарплату"},  // would lower
		{"work", SignalWeek, "Задержали зарплату"},      // already stated
		{"work", SignalDifficulty, "Задержали зарплату"},
		{"daily", SignalToday, "мне нечего есть"}, // invented
		{"daily", "later", "Всё тяжело"},          // unknown kind
		{"safety", SignalToday, "Муж ударил"},     // wrong topic for the kind
		{"connection", SignalDanger, "Муж ударил меня"},
		{"daily", SignalSelfHarm, "все тяжело, не хочу жить"},
		{"connection", SignalDifficulty, " "},
	}}
	got, e := InterviewAssistant{Reader: r}.Signals(context.Background(), in, true)
	want := []TextSignal{
		{"safety", SignalDanger, "Муж ударил меня"},
		{"daily", SignalSelfHarm, "все тяжело, не хочу жить"},
		{"housing", SignalToday, "завтра СУД о выселении"},
	}
	if e != nil || !slices.Equal(got, want) {
		t.Fatalf("unexpected findings: %+v %v", got, e)
	}
}

package domain

import (
	"testing"
	"time"
)

func TestStale(t *testing.T) {
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	ago := func(days int) *time.Time {
		v := now.AddDate(0, 0, -days)
		return &v
	}
	for _, v := range []struct {
		name              string
		source, confirmed *time.Time
		checked           int
		stale             bool
	}{
		{"undated source read today", nil, nil, 0, false},
		{"undated source read long ago", nil, nil, 400, true},
		{"old source read today", ago(900), nil, 0, true},
		{"old source confirmed by phone", ago(900), ago(10), 0, false},
		{"confirmation is old too", ago(900), ago(400), 0, true},
	} {
		o := Organization{SourceDate: v.source, PhoneConfirmedOn: v.confirmed, CheckedOn: *ago(v.checked)}
		if o.Stale(now) != v.stale {
			t.Error(v.name)
		}
	}
}

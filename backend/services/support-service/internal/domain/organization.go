package domain

import (
	"errors"
	"time"
)

var ErrInvalid = errors.New("invalid catalogue request")
var ErrNotFound = errors.New("organization unavailable")

type Phone struct {
	Number string `json:"number"`
	Label  string `json:"label"`
}

// Organization is a public card. It contains no data about people who ask for help.
type Organization struct {
	ID, Name, City, Address, URL, Hours, Conditions, Source string
	Kinds                                                   []string
	Phones                                                  []Phone
	// SourceDate is the date of the source itself, when it states one.
	SourceDate       *time.Time
	CheckedOn        time.Time
	PhoneConfirmedOn *time.Time
	Hidden           bool
}

// freshFor is how long a contact is shown without a warning.
const freshFor = 365 * 24 * time.Hour

// Stale compares the best available evidence with now: a phone call, then the
// date of the source, then the day an undated source was read.
func (o Organization) Stale(now time.Time) bool {
	seen := o.CheckedOn
	if o.SourceDate != nil {
		seen = *o.SourceDate
	}
	if o.PhoneConfirmedOn != nil && o.PhoneConfirmedOn.After(seen) {
		seen = *o.PhoneConfirmedOn
	}
	return now.Sub(seen) > freshFor
}

var Kinds = []string{"housing", "jobs", "psychologist", "social"}

// Cities with their own entries. Elsewhere only national services are listed.
var Cities = []string{"almaty", "astana"}

type Action string

const (
	Confirm Action = "confirm"
	Hide    Action = "hide"
	Show    Action = "show"
)

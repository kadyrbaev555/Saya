package domain

import "time"

// Retention is how long results are kept. It matches the Survey service and the
// text shown before consent.
const Retention = 365 * 24 * time.Hour

// Saved is a stored result for the export.
type Saved struct {
	CreatedAt   time.Time          `json:"created_at"`
	CompletedAt *time.Time         `json:"completed_at,omitempty"`
	Result      Result             `json:"result"`
	Outcomes    map[string]Outcome `json:"outcomes,omitempty"`
}

// SavedAppeal is the public text of the person in the export.
type SavedAppeal struct {
	Description string `json:"description" db:"description"`
	State       string `json:"state" db:"state"`
}

// Export holds everything this service keeps about one person. Payment tokens
// are reported only as a linked card.
type Export struct {
	Results     []Saved       `json:"results"`
	Appeals     []SavedAppeal `json:"appeals"`
	CardLinked  bool          `json:"payout_card_linked"`
	PushDevices int           `json:"push_devices"`
}

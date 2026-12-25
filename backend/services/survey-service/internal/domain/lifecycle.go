package domain

import (
	"encoding/json"
	"time"
)

// Retention is how long answers are kept. It matches the Assessment service
// and the text shown before consent.
const Retention = 365 * 24 * time.Hour

// Saved is a stored submission for the export.
type Saved struct {
	ID        string          `json:"id" db:"id"`
	CreatedAt time.Time       `json:"created_at" db:"created_at"`
	Answers   json.RawMessage `json:"answers" db:"answers"`
}

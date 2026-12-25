package domain

import (
	"errors"
	"time"
)

var ErrCredentials = errors.New("invalid credentials")
var ErrConflict = errors.New("account unavailable")
var ErrValidation = errors.New("invalid input")
var ErrPassword = errors.New("password mismatch")
var ErrLastAdmin = errors.New("the last administrator cannot be deleted")

type User struct {
	ID       string `db:"id"`
	Email    string `db:"email"`
	Role     string `db:"role"`
	Password string `db:"password_hash"`
}

// Profile is what the service keeps about a person, for the export.
type Profile struct {
	Email     string    `json:"email" db:"email"`
	FullName  string    `json:"full_name" db:"full_name"`
	Phone     string    `json:"phone" db:"phone"`
	Role      string    `json:"role" db:"role"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}
type Session struct {
	Access, Refresh string
	User            User
}

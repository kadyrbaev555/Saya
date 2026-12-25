package application

import (
	"context"
	"time"

	"saya/auth-service/internal/domain"
)

// AccountStore deletes accounts and remembers what other services must erase.
type AccountStore interface {
	Profile(context.Context, string) (domain.Profile, error)
	DeleteAccount(context.Context, string) error
	EraseDue(ctx context.Context, repeatAfter time.Duration, erase func(context.Context, string) error) error
}

// Eraser deletes the data of a person outside this service. It is idempotent.
type Eraser interface {
	Erase(ctx context.Context, user string) error
}

type Accounts struct {
	Repo     Repository
	Store    AccountStore
	Password Password
	Eraser   Eraser
}

// Delete asks for the password: an open session is not enough to lose an account.
func (s Accounts) Delete(ctx context.Context, user, password string) error {
	u, e := s.Repo.Get(ctx, user)
	if e != nil {
		return e
	}
	if len(password) > 128 || !s.Password.Verify(password, u.Password) {
		return domain.ErrPassword
	}
	return s.Store.DeleteAccount(ctx, user)
}

// repeatErasure exceeds the life of an access token. A device that was signed in
// can still save data until then, so the data is erased once more afterwards.
const repeatErasure = 20 * time.Minute

func (s Accounts) EraseDue(ctx context.Context) error {
	return s.Store.EraseDue(ctx, repeatErasure, s.Eraser.Erase)
}

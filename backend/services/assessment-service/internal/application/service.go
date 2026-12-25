package application

import (
	"context"
	"saya/assessment-service/internal/domain"
	"time"
)

type Repository interface {
	History(context.Context, string, string) (domain.WeeklyHistory, error)
	SetDevice(context.Context, string, string, bool) error
	Create(context.Context, string, string, domain.Signal) error
	Input(context.Context, string, string) (domain.Signal, error)
	Get(context.Context, string, string) (domain.Result, error)
	Complete(context.Context, string, string, []string, string, bool) error
	RecoverStale(context.Context, time.Duration) error
	SetOutcome(context.Context, string, string, string, domain.Outcome) error
}
type InputSource interface {
	Fetch(context.Context, string, string) (domain.Signal, error)
}
type Service struct {
	Repo   Repository
	Source InputSource
}

func (s Service) Start(ctx context.Context, id, user string) error {
	signal, e := s.Source.Fetch(ctx, id, user)
	if e != nil {
		return e
	}
	return s.Repo.Create(ctx, id, user, signal)
}
func (s Service) Get(ctx context.Context, id, user string) (domain.Result, error) {
	result, e := s.Repo.Get(ctx, id, user)
	if e == domain.ErrNotFound {
		signal, err := s.Source.Fetch(ctx, id, user)
		if err != nil {
			return result, err
		}
		// The queued job may be delayed or lost. Creation is idempotent, so the
		// owner's request can store the result without waiting for the broker.
		if err = s.Repo.Create(ctx, id, user, signal); err == nil {
			return s.Repo.Get(ctx, id, user)
		}
		return domain.Build(id, "pending", signal, nil, ""), nil
	}
	return result, e
}
func (s Service) Complete(ctx context.Context, id, user string, codes []string, provider string, failed bool) error {
	if provider == domain.SelfReport && !failed && len(codes) == 0 {
		signal, err := s.Repo.Input(ctx, id, user)
		if err != nil {
			return err
		}
		if !signal.SelfAssessed() {
			return domain.ErrInvalid
		}
		return s.Repo.Complete(ctx, id, user, nil, provider, false)
	}
	if !failed {
		if e := domain.Validate(codes); e != nil {
			return e
		}
		if provider != "demonstration-mock" && provider != "external-http" && provider != "gemini" {
			return domain.ErrInvalid
		}
	}
	return s.Repo.Complete(ctx, id, user, codes, provider, failed)
}

// SetOutcome records whether the suggested help worked. An empty outcome
// removes the record.
func (s Service) SetOutcome(ctx context.Context, id, user, topic string, outcome domain.Outcome) error {
	result, e := s.Repo.Get(ctx, id, user)
	if e != nil {
		return e
	}
	if !result.AcceptsOutcome(topic, outcome) {
		return domain.ErrInvalid
	}
	return s.Repo.SetOutcome(ctx, id, user, topic, outcome)
}

// staleAfter exceeds the full bounded retry budget of the assessment and AI queues.
const staleAfter = 10 * time.Minute

// Recover finishes results whose job was lost or exhausted its retries.
func (s Service) Recover(ctx context.Context) error {
	return s.Repo.RecoverStale(ctx, staleAfter)
}

package application

import (
	"context"
	"slices"

	"saya/support-service/internal/domain"
)

type Repository interface {
	List(ctx context.Context, kind, city string) ([]domain.Organization, error)
	All(context.Context) ([]domain.Organization, error)
	Review(context.Context, string, domain.Action) error
}
type Service struct{ Repo Repository }

// List returns visible entries of the city followed by national services.
func (s Service) List(ctx context.Context, kind, city string) ([]domain.Organization, error) {
	if !slices.Contains(domain.Kinds, kind) || city != "" && !slices.Contains(domain.Cities, city) {
		return nil, domain.ErrInvalid
	}
	return s.Repo.List(ctx, kind, city)
}

func (s Service) Review(ctx context.Context, id string, action domain.Action) error {
	if id == "" || action != domain.Confirm && action != domain.Hide && action != domain.Show {
		return domain.ErrInvalid
	}
	return s.Repo.Review(ctx, id, action)
}

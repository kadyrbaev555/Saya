package application

import (
	"context"
	"errors"
	"testing"

	"saya/assessment-service/internal/domain"
)

type repositoryStub struct {
	Repository
	stored bool
	fail   bool
}

func (r *repositoryStub) Get(context.Context, string, string) (domain.Result, error) {
	if !r.stored {
		return domain.Result{}, domain.ErrNotFound
	}
	return domain.Result{Status: "completed"}, nil
}
func (r *repositoryStub) Create(context.Context, string, string, domain.Signal) error {
	if r.fail {
		return errors.New("injected failure")
	}
	r.stored = true
	return nil
}

type sourceStub struct{ err error }

func (s sourceStub) Fetch(context.Context, string, string) (domain.Signal, error) {
	return domain.Signal{SourceVersion: 2, ImmediateThreat: true}, s.err
}

func TestGetDoesNotDependOnBroker(t *testing.T) {
	ctx := context.Background()
	r, e := Service{Repo: &repositoryStub{}, Source: sourceStub{}}.Get(ctx, "id", "user")
	if e != nil || r.Status != "completed" {
		t.Fatal("lost job was not recovered", r, e)
	}
	r, e = Service{Repo: &repositoryStub{fail: true}, Source: sourceStub{}}.Get(ctx, "id", "user")
	if e != nil || r.Status != "pending" || !r.ImmediateThreat || len(r.Recommendations) == 0 {
		t.Fatal("explicit threat rule lost during storage failure", r, e)
	}
	repo := &repositoryStub{}
	if _, e = (Service{Repo: repo, Source: sourceStub{err: domain.ErrNotFound}}).Get(ctx, "id", "stranger"); e != domain.ErrNotFound || repo.stored {
		t.Fatal("ownership failed", e)
	}
}

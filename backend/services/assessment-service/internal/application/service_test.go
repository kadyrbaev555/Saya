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

func (r *repositoryStub) Delete(context.Context, string, string) error {
	r.stored = false
	return nil
}

type sourceStub struct{ err error }

func (sourceStub) Delete(context.Context, string, string) error { return nil }
func (sourceStub) Erase(context.Context, string) error          { return errors.New("injected failure") }

// deletedMeanwhile loses the survey after the first read.
type deletedMeanwhile struct {
	sourceStub
	reads int
}

func (s *deletedMeanwhile) Fetch(context.Context, string, string) (domain.Signal, error) {
	s.reads++
	if s.reads > 1 {
		return domain.Signal{}, domain.ErrNotFound
	}
	return domain.Signal{SourceVersion: 2}, nil
}

func TestDeletedSurveyLeavesNoResult(t *testing.T) {
	ctx := context.Background()
	repo := &repositoryStub{}
	if e := (Service{Repo: repo, Source: &deletedMeanwhile{}}).Start(ctx, "id", "user"); e != nil || repo.stored {
		t.Fatal("job restored a deleted survey", e)
	}
	if _, e := (Service{Repo: repo, Source: &deletedMeanwhile{}}).Get(ctx, "id", "user"); e != domain.ErrNotFound || repo.stored {
		t.Fatal("reading restored a deleted survey", e)
	}
	repo.stored = true
	if e := (Service{Repo: repo, Source: sourceStub{err: domain.ErrNotFound}}).Start(ctx, "id", "user"); e != nil || repo.stored {
		t.Fatal("repeated job kept the result", e)
	}
	repo.stored = true
	if e := (Service{Repo: repo, Source: sourceStub{err: errors.New("injected failure")}}).Start(ctx, "id", "user"); e == nil || !repo.stored {
		t.Fatal("an outage must not delete results", e)
	}
	// repositoryStub has no Erase: reaching it would panic.
	if e := (Service{Repo: repo, Source: sourceStub{}}).Erase(ctx, "user", true); e == nil {
		t.Fatal("results erased before surveys")
	}
}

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

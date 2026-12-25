package adapters

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"saya/support-service/internal/domain"
)

type Repository struct{ DB *sqlx.DB }

type row struct {
	ID               string         `db:"id"`
	Name             string         `db:"name"`
	Kinds            pq.StringArray `db:"kinds"`
	City             string         `db:"city"`
	Address          string         `db:"address"`
	Phones           []byte         `db:"phones"`
	URL              string         `db:"url"`
	Hours            string         `db:"hours"`
	Conditions       string         `db:"conditions"`
	Source           string         `db:"source"`
	SourceDate       *time.Time     `db:"source_date"`
	CheckedOn        time.Time      `db:"checked_on"`
	PhoneConfirmedOn *time.Time     `db:"phone_confirmed_on"`
	Hidden           bool           `db:"hidden"`
}

func (r Repository) List(ctx context.Context, kind, city string) ([]domain.Organization, error) {
	return r.query(ctx, "SELECT * FROM organizations WHERE NOT hidden AND $1=ANY(kinds) AND city IN ('',$2) ORDER BY city='',name", kind, city)
}

// All includes hidden entries for the moderator.
func (r Repository) All(ctx context.Context) ([]domain.Organization, error) {
	return r.query(ctx, "SELECT * FROM organizations ORDER BY phone_confirmed_on NULLS FIRST,city='',name")
}

func (r Repository) query(ctx context.Context, query string, args ...any) ([]domain.Organization, error) {
	var rows []row
	if e := r.DB.SelectContext(ctx, &rows, query, args...); e != nil {
		return nil, e
	}
	out := make([]domain.Organization, 0, len(rows))
	for _, v := range rows {
		o := domain.Organization{ID: v.ID, Name: v.Name, Kinds: v.Kinds, City: v.City, Address: v.Address, URL: v.URL, Hours: v.Hours, Conditions: v.Conditions, Source: v.Source, SourceDate: v.SourceDate, CheckedOn: v.CheckedOn, PhoneConfirmedOn: v.PhoneConfirmedOn, Hidden: v.Hidden}
		if e := json.Unmarshal(v.Phones, &o.Phones); e != nil {
			return nil, e
		}
		out = append(out, o)
	}
	return out, nil
}

func (r Repository) Review(ctx context.Context, id string, action domain.Action) error {
	query := "UPDATE organizations SET hidden=false WHERE id=$1"
	switch action {
	case domain.Confirm:
		query = "UPDATE organizations SET phone_confirmed_on=current_date WHERE id=$1"
	case domain.Hide:
		query = "UPDATE organizations SET hidden=true WHERE id=$1"
	}
	result, e := r.DB.ExecContext(ctx, query, id)
	if e != nil {
		return e
	}
	if n, e := result.RowsAffected(); e != nil || n == 0 {
		if e != nil {
			return e
		}
		return domain.ErrNotFound
	}
	return nil
}

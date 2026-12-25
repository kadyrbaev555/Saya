package adapters

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "saya/contracts/support/v1"
	"saya/support-service/internal/application"
	"saya/support-service/internal/domain"
)

func TestCatalogue(t *testing.T) {
	dsn := os.Getenv("TEST_SUPPORT_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_SUPPORT_DATABASE_URL required")
	}
	db, e := sqlx.Connect("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("CREATE SCHEMA catalogue_test"); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("DROP SCHEMA catalogue_test CASCADE")
	if _, e = db.Exec("SET search_path TO catalogue_test"); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"00001_organizations.sql", "00002_first_entries.sql"} {
		body, e := os.ReadFile("../../migrations/" + name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(strings.Split(string(body), "-- +goose Down")[0]); e != nil {
			t.Fatal(name, e)
		}
	}
	ctx := context.Background()
	s := Server{Service: application.Service{Repo: Repository{DB: db}}}
	list := func(kind, city string) []*pb.Organization {
		t.Helper()
		v, e := s.List(ctx, &pb.ListRequest{Kind: kind, City: city})
		if e != nil {
			t.Fatal(e)
		}
		return v.Items
	}

	for _, kind := range domain.Kinds {
		if len(list(kind, "almaty")) == 0 {
			t.Fatal("nothing to offer", kind)
		}
		national := false
		for _, o := range list(kind, "astana") {
			if o.City == "almaty" || national && o.City != "" {
				t.Fatal("wrong city or order", o.Id)
			}
			national = o.City == ""
		}
		for _, o := range list(kind, "") {
			if o.City != "" {
				t.Fatal("local entry offered elsewhere", o.Id)
			}
		}
	}
	all, e := s.List(ctx, &pb.ListRequest{Review: true})
	if e != nil {
		t.Fatal(e)
	}
	for _, o := range all.Items {
		source, e := url.Parse(o.Source)
		if e != nil || source.Host == "" || o.CheckedOn == "" || o.Conditions == "" || len(o.Phones) == 0 && o.Url == "" {
			t.Fatal("entry cannot be checked or used", o.Id)
		}
		if o.PhoneConfirmedOn != "" {
			t.Fatal("nobody has called yet", o.Id)
		}
	}

	review := func(id, action string) codes.Code {
		_, e := s.Review(ctx, &pb.ReviewRequest{Id: id, Action: action})
		return status.Code(e)
	}
	first := list("housing", "almaty")[0].Id
	before := len(list("housing", "almaty"))
	if review(first, "hide") != codes.OK || len(list("housing", "almaty")) != before-1 {
		t.Fatal("hidden entry is still offered")
	}
	if review(first, "show") != codes.OK || review(first, "confirm") != codes.OK {
		t.Fatal("review failed")
	}
	for _, o := range list("housing", "almaty") {
		if o.Id == first && (o.PhoneConfirmedOn == "" || o.Stale) {
			t.Fatal("confirmation lost")
		}
	}
	if review("missing", "hide") != codes.NotFound || review(first, "delete") != codes.InvalidArgument {
		t.Fatal("invalid review accepted")
	}
	if _, e = s.List(ctx, &pb.ListRequest{Kind: "other"}); status.Code(e) != codes.InvalidArgument {
		t.Fatal("unknown kind accepted")
	}
	if _, e = s.List(ctx, &pb.ListRequest{Kind: "jobs", City: "paris"}); status.Code(e) != codes.InvalidArgument {
		t.Fatal("unknown city accepted")
	}
}

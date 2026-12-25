package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	sp "saya/contracts/support/v1"
)

type catalogueStub struct {
	sp.SupportClient
	list   *sp.ListRequest
	review *sp.ReviewRequest
}

func (s *catalogueStub) List(_ context.Context, in *sp.ListRequest, _ ...grpc.CallOption) (*sp.OrganizationList, error) {
	s.list = in
	return &sp.OrganizationList{Items: []*sp.Organization{{Id: "one", Hidden: true}}}, nil
}
func (s *catalogueStub) Review(_ context.Context, in *sp.ReviewRequest, _ ...grpc.CallOption) (*sp.Empty, error) {
	s.review = in
	return &sp.Empty{}, nil
}

func TestCatalogueAccess(t *testing.T) {
	service, identity := &catalogueStub{}, &appealIdentity{role: "USER"}
	router := gin.New()
	registerCatalogue(router, service, identity, func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(401)
		}
	}, func(c *gin.Context, err error) { t.Error(err); c.Status(500) })
	send := func(method, path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/support/organizations"+path, nil)
		req.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	guest := send(http.MethodGet, "?kind=housing&city=almaty&review=true", "")
	if guest.Code != 200 || service.list.Review || service.list.Kind != "housing" || service.list.City != "almaty" || strings.Contains(guest.Body.String(), "hidden") {
		t.Fatal("public list", guest.Code, service.list)
	}
	if send(http.MethodGet, "/review", "").Code != 401 || send(http.MethodGet, "/review", "user").Code != 403 || send(http.MethodPost, "/one/hide", "user").Code != 403 || service.review != nil {
		t.Fatal("catalogue review is open")
	}
	identity.role = "ADMIN"
	if send(http.MethodGet, "/review", "admin").Code != 200 || !service.list.Review {
		t.Fatal("moderator list")
	}
	if send(http.MethodPost, "/one/confirm", "admin").Code != 204 || service.review.Id != "one" || service.review.Action != "confirm" {
		t.Fatal("moderator action")
	}
}

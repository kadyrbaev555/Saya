package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "saya/contracts/auth/v1"
	wp "saya/contracts/workflow/v1"
)

type accountStub struct{ pb.AuthClient }

func (accountStub) Export(_ context.Context, in *pb.Identity, _ ...grpc.CallOption) (*pb.PersonalData, error) {
	return &pb.PersonalData{Json: []byte(`{"id":"` + in.UserId + `"}`)}, nil
}
func (accountStub) DeleteAccount(_ context.Context, in *pb.AccountDeletion, _ ...grpc.CallOption) (*pb.Empty, error) {
	if in.UserId != "owner" || in.Password != "right" {
		return nil, status.Error(codes.PermissionDenied, "password mismatch")
	}
	return &pb.Empty{}, nil
}

type surveyExport struct{ wp.SurveyClient }

func (surveyExport) Export(context.Context, *wp.Owner, ...grpc.CallOption) (*wp.PersonalData, error) {
	return &wp.PersonalData{Json: []byte(`[]`)}, nil
}

type assessmentData struct {
	wp.AssessmentClient
	deleted *wp.OwnedID
	erased  *wp.EraseRequest
	down    bool
}

func (s *assessmentData) Export(context.Context, *wp.Owner, ...grpc.CallOption) (*wp.PersonalData, error) {
	if s.down {
		return nil, status.Error(codes.Unavailable, "down")
	}
	return &wp.PersonalData{Json: []byte(`{"results":[]}`)}, nil
}
func (s *assessmentData) Delete(_ context.Context, in *wp.OwnedID, _ ...grpc.CallOption) (*wp.Empty, error) {
	s.deleted = in
	return &wp.Empty{}, nil
}
func (s *assessmentData) Erase(_ context.Context, in *wp.EraseRequest, _ ...grpc.CallOption) (*wp.Empty, error) {
	s.erased = in
	return &wp.Empty{}, nil
}

func TestPersonalData(t *testing.T) {
	service, forgotten := &assessmentData{}, 0
	router := gin.New()
	registerPersonalData(router, accountStub{}, surveyExport{}, service, func(c *gin.Context) {
		if c.GetHeader("Authorization") == "" {
			c.AbortWithStatus(401)
		}
		c.Set("user_id", "owner")
	}, func(c *gin.Context, err error) {
		c.Status(map[codes.Code]int{codes.PermissionDenied: 403, codes.Unavailable: 503}[status.Code(err)])
	}, func(*gin.Context) { forgotten++ })
	send := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	const id = "/assessments/6f1c1f0e-0f2b-4f4e-9d0a-111111111111/delete"
	for path, method := range map[string]string{"/users/me/export": http.MethodGet, id: http.MethodPost, "/surveys/delete": http.MethodPost, "/users/me/delete": http.MethodPost} {
		if code := send(method, path, "", `{"password":"right"}`).Code; code != 401 {
			t.Fatal("open to guests", path, code)
		}
	}
	if service.deleted != nil || service.erased != nil {
		t.Fatal("guest deleted data")
	}
	var export struct {
		Account struct{ ID string }
		Surveys []any
	}
	w := send(http.MethodGet, "/users/me/export", "user", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &export) != nil || export.Account.ID != "owner" || export.Surveys == nil {
		t.Fatal("export", w.Code, w.Body)
	}
	service.down = true
	if code := send(http.MethodGet, "/users/me/export", "user", "").Code; code != 503 {
		t.Fatal("partial export looks complete", code)
	}
	if send(http.MethodPost, "/assessments/x/delete", "user", "{}").Code != 400 || send(http.MethodPost, id, "user", "{}").Code != 204 || service.deleted.UserId != "owner" {
		t.Fatal("deleting a survey")
	}
	if send(http.MethodPost, "/surveys/delete", "user", "{}").Code != 204 || service.erased.UserId != "owner" || service.erased.Account {
		t.Fatal("deleting all surveys")
	}
	for body, code := range map[string]int{"{}": 400, `{"password":"wrong"}`: 403} {
		if got := send(http.MethodPost, "/users/me/delete", "user", body).Code; got != code || forgotten != 0 {
			t.Fatal("account deletion", body, got)
		}
	}
	if send(http.MethodPost, "/users/me/delete", "user", `{"password":"right"}`).Code != 204 || forgotten != 1 {
		t.Fatal("account deletion")
	}
}

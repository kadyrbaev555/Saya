package grpcadapter

import (
	"context"
	"encoding/json"
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"saya/auth-service/internal/application"
	"saya/auth-service/internal/domain"
	pb "saya/contracts/auth/v1"
)

type Server struct {
	pb.UnimplementedAuthServer
	Registration   application.Registration
	Service        *application.Service
	Accounts       application.Accounts
	RealtimeSigner application.RealtimeSigner
}

func mapped(e error) error {
	switch {
	case errors.Is(e, application.ErrResendTooSoon):
		return status.Error(codes.ResourceExhausted, "try again later")
	case errors.Is(e, application.ErrDelivery):
		return status.Error(codes.Unavailable, "email unavailable")
	case e == nil:
		return nil
	case errors.Is(e, domain.ErrValidation):
		return status.Error(codes.InvalidArgument, "invalid input")
	case errors.Is(e, domain.ErrConflict):
		return status.Error(codes.AlreadyExists, "account unavailable")
	case errors.Is(e, domain.ErrPassword):
		return status.Error(codes.PermissionDenied, "password mismatch")
	case errors.Is(e, domain.ErrLastAdmin):
		return status.Error(codes.FailedPrecondition, "last administrator")
	case errors.Is(e, domain.ErrCredentials):
		return status.Error(codes.Unauthenticated, "invalid credentials")
	default:
		return status.Error(codes.Internal, "operation failed")
	}
}
func user(u domain.User) *pb.User { return &pb.User{Id: u.ID, Email: u.Email, Role: u.Role} }
func session(s domain.Session, e error) (*pb.Session, error) {
	if e != nil {
		return nil, mapped(e)
	}
	return &pb.Session{AccessToken: s.Access, RefreshToken: s.Refresh, User: user(s.User)}, nil
}
func (s *Server) StartRegistration(c context.Context, r *pb.RegistrationInput) (*pb.RegistrationChallenge, error) {
	id, err := s.Registration.Start(c, r.FullName, r.Phone, r.Email, r.Password)
	if err != nil {
		return nil, mapped(err)
	}
	return &pb.RegistrationChallenge{Id: id}, nil
}
func (s *Server) ConfirmRegistration(c context.Context, r *pb.RegistrationCode) (*pb.Session, error) {
	v, e := s.Registration.Confirm(c, r.Id, r.Code)
	return session(v, e)
}
func (s *Server) Login(c context.Context, r *pb.Credentials) (*pb.Session, error) {
	v, e := s.Service.Login(c, r.Email, r.Password)
	return session(v, e)
}
func (s *Server) Refresh(c context.Context, r *pb.RefreshRequest) (*pb.Session, error) {
	v, e := s.Service.Refresh(c, r.Token)
	return session(v, e)
}
func (s *Server) Logout(c context.Context, r *pb.RefreshRequest) (*pb.Empty, error) {
	e := s.Service.Logout(c, r.Token)
	return &pb.Empty{}, mapped(e)
}
func (s *Server) Me(c context.Context, r *pb.Identity) (*pb.User, error) {
	u, e := s.Service.Repo.Get(c, r.UserId)
	if e != nil {
		return nil, status.Error(codes.NotFound, "user unavailable")
	}
	return user(u), nil
}

func (s *Server) Export(c context.Context, r *pb.Identity) (*pb.PersonalData, error) {
	v, e := s.Accounts.Store.Profile(c, r.UserId)
	if e != nil {
		return nil, status.Error(codes.NotFound, "user unavailable")
	}
	body, e := json.Marshal(v)
	if e != nil {
		return nil, mapped(e)
	}
	return &pb.PersonalData{Json: body}, nil
}
func (s *Server) DeleteAccount(c context.Context, r *pb.AccountDeletion) (*pb.Empty, error) {
	if e := s.Accounts.Delete(c, r.UserId, r.Password); e != nil {
		return nil, mapped(e)
	}
	return &pb.Empty{}, nil
}

func (s *Server) Realtime(c context.Context, r *pb.RealtimeRequest) (*pb.RealtimeToken, error) {
	v, exp, e := s.Service.Realtime(c, r.UserId, r.Channel, s.RealtimeSigner)
	if e != nil {
		return nil, mapped(e)
	}
	return &pb.RealtimeToken{Token: v, ExpiresAt: exp, Channel: r.Channel}, nil
}

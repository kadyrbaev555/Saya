package adapters

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "saya/contracts/support/v1"
	"saya/support-service/internal/application"
	"saya/support-service/internal/domain"
)

type Server struct {
	pb.UnimplementedSupportServer
	Service application.Service
}

func (s Server) List(ctx context.Context, in *pb.ListRequest) (*pb.OrganizationList, error) {
	var items []domain.Organization
	var e error
	if in.Review {
		items, e = s.Service.Repo.All(ctx)
	} else {
		items, e = s.Service.List(ctx, in.Kind, in.City)
	}
	if e != nil {
		return nil, failure(e)
	}
	out, now := &pb.OrganizationList{}, time.Now()
	for _, o := range items {
		v := &pb.Organization{Id: o.ID, Name: o.Name, Kinds: o.Kinds, City: o.City, Address: o.Address, Url: o.URL, Hours: o.Hours, Conditions: o.Conditions, Source: o.Source, SourceDate: date(o.SourceDate), CheckedOn: date(&o.CheckedOn), PhoneConfirmedOn: date(o.PhoneConfirmedOn), Stale: o.Stale(now), Hidden: o.Hidden}
		for _, p := range o.Phones {
			v.Phones = append(v.Phones, &pb.Phone{Number: p.Number, Label: p.Label})
		}
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func (s Server) Review(ctx context.Context, in *pb.ReviewRequest) (*pb.Empty, error) {
	if e := s.Service.Review(ctx, in.Id, domain.Action(in.Action)); e != nil {
		return nil, failure(e)
	}
	return &pb.Empty{}, nil
}

func date(v *time.Time) string {
	if v == nil {
		return ""
	}
	return v.Format(time.DateOnly)
}

func failure(e error) error {
	switch {
	case errors.Is(e, domain.ErrInvalid):
		return status.Error(codes.InvalidArgument, "invalid catalogue request")
	case errors.Is(e, domain.ErrNotFound):
		return status.Error(codes.NotFound, "organization unavailable")
	}
	return status.Error(codes.Internal, "catalogue unavailable")
}

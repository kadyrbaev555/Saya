package adapters

import (
	"context"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"regexp"
	"saya/assessment-service/internal/application"
	"saya/assessment-service/internal/domain"
	pb "saya/contracts/workflow/v1"
)

type Source struct{ Client pb.SurveyClient }

func (s Source) Fetch(c context.Context, id, user string) (domain.Signal, error) {
	v, e := s.Client.Input(c, &pb.OwnedID{Id: id, UserId: user})
	if e != nil {
		if status.Code(e) == codes.NotFound {
			return domain.Signal{}, domain.ErrNotFound
		}
		return domain.Signal{}, e
	}
	var unsafe *bool
	if answer, ok := v.Answers["unsafe_at_home"]; ok {
		unsafe = &answer
	}
	urgency := map[string]domain.Urgency{}
	for topic, value := range v.Urgency {
		urgency[topic] = domain.Urgency(value)
	}
	return domain.Signal{Ratings: v.Ratings, Summary: v.Summary, Needs: v.Needs, Urgency: urgency, Support: v.Support, Priority: v.Priority, Type: "survey", SourceVersion: v.Version, ImmediateThreat: v.Answers["immediate_threat"], UnsafeAtHome: unsafe, InformationRequested: v.Answers["information_requested"], ExternalConsent: v.ExternalLlmConsent}, nil
}

type Server struct {
	pb.UnimplementedAssessmentServer
	AppealService application.AppealService
	Payments      *TestPayments
	PushAvailable bool
	Service       application.Service
}

func (s Server) Get(c context.Context, v *pb.OwnedID) (*pb.Result, error) {
	r, e := s.Service.Get(c, v.Id, v.UserId)
	if e != nil {
		if e == domain.ErrNotFound {
			return nil, status.Error(codes.NotFound, "assessment unavailable")
		}
		return nil, status.Error(codes.Internal, "assessment unavailable")
	}
	return &pb.Result{Version: r.Version, Ratings: r.Ratings, Percentage: r.Percentage, Summary: r.Summary, Directions: r.Directions, Needs: needLevels(r), Id: r.ID, Status: r.Status, ImmediateThreatReported: r.ImmediateThreat, Recommendations: r.Recommendations, Disclaimer: r.Disclaimer, Provider: r.Provider}, nil
}
func needLevels(r domain.Result) []*pb.NeedLevel {
	var out []*pb.NeedLevel
	for _, n := range r.Needs {
		x := r.Explain(n)
		out = append(out, &pb.NeedLevel{Topic: n.Topic, Level: string(n.Level), Reasons: x.Reasons, FirstStep: x.FirstStep, Direction: x.Direction, Trend: string(n.Trend), Outcome: string(r.Outcomes[n.Topic])})
	}
	return out
}
func (s Server) SetOutcome(c context.Context, v *pb.OutcomeRequest) (*pb.Empty, error) {
	switch e := s.Service.SetOutcome(c, v.Id, v.UserId, v.Topic, domain.Outcome(v.Outcome)); e {
	case nil:
		return &pb.Empty{}, nil
	case domain.ErrNotFound:
		return nil, status.Error(codes.NotFound, "assessment unavailable")
	case domain.ErrInvalid:
		return nil, status.Error(codes.InvalidArgument, "invalid outcome")
	default:
		return nil, status.Error(codes.Internal, "outcome unavailable")
	}
}
func (s Server) Input(c context.Context, v *pb.OwnedID) (*pb.Submission, error) {
	r, e := s.Service.Repo.Input(c, v.Id, v.UserId)
	if e == domain.ErrNotFound {
		return nil, status.Error(codes.NotFound, "input unavailable")
	}
	if e != nil {
		return nil, status.Error(codes.Internal, "input unavailable")
	}
	return &pb.Submission{UserId: v.UserId, Version: r.SourceVersion, Ratings: r.Ratings, Needs: r.Needs, ExternalLlmConsent: r.ExternalConsent, Answers: map[string]bool{"immediate_threat": r.ImmediateThreat, "information_requested": r.InformationRequested}}, nil
}
func (s Server) Complete(c context.Context, v *pb.Completion) (*pb.Empty, error) {
	e := s.Service.Complete(c, v.Id, v.UserId, v.Recommendations, v.Provider, v.Failed)
	if e == domain.ErrInvalid {
		return nil, status.Error(codes.InvalidArgument, "invalid structured result")
	}
	if e != nil {
		return nil, status.Error(codes.Internal, "completion failed")
	}
	return &pb.Empty{}, nil
}

var installationID = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

func (s Server) History(ctx context.Context, in *pb.HistoryRequest) (*pb.WeeklyHistory, error) {
	if in.BeforeId != "" {
		if _, err := uuid.Parse(in.BeforeId); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid cursor")
		}
	}
	h, err := s.Service.Repo.History(ctx, in.UserId, in.BeforeId)
	if err != nil {
		return nil, status.Error(codes.Internal, "history unavailable")
	}
	out := &pb.WeeklyHistory{NextDue: h.NextDue, ReminderDue: h.Due, NextCursor: h.NextCursor, PushAvailable: s.PushAvailable}
	for _, v := range h.Entries {
		out.Entries = append(out.Entries, &pb.WeeklyEntry{Id: v.ID, CompletedAt: v.CompletedAt, Version: v.Result.Version, Percentage: v.Result.Percentage, Ratings: v.Result.Ratings, Directions: v.Result.Directions, Needs: needLevels(v.Result)})
	}
	return out, nil
}
func (s Server) SetDevice(ctx context.Context, in *pb.DeviceRequest) (*pb.Empty, error) {
	if !installationID.MatchString(in.Token) {
		return nil, status.Error(codes.InvalidArgument, "invalid installation")
	}
	if in.Enabled && !s.PushAvailable {
		return nil, status.Error(codes.Unavailable, "push unavailable")
	}
	if err := s.Service.Repo.SetDevice(ctx, in.UserId, in.Token, in.Enabled); err != nil {
		return nil, status.Error(codes.Internal, "device update unavailable")
	}
	return &pb.Empty{}, nil
}

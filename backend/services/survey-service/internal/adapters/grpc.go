package adapters

import (
	"context"
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "saya/contracts/workflow/v1"
	"saya/survey-service/internal/application"
	"saya/survey-service/internal/domain"
)

type Server struct {
	pb.UnimplementedSurveyServer
	Service application.Service
}

func (s Server) Interview(_ context.Context, r *pb.InterviewRequest) (*pb.Questionnaire, error) {
	version := r.Version
	if version == 0 {
		// Clients released before version 3 do not send a version.
		version = 2
	}
	if version != 2 && version != 3 {
		return nil, status.Error(codes.InvalidArgument, "unsupported questionnaire version")
	}
	q := &pb.Questionnaire{Id: "saya-week", Version: version, Disclaimer: "Вспомните последние семь дней. Можно пропустить любой вопрос и вернуться к ответам перед сохранением."}
	for _, topic := range domain.Topics {
		question := &pb.Question{Id: topic.ID, Variants: domain.Variants[topic.ID], Label: topic.Question}
		if version == 3 {
			question.Scale = domain.Scales[topic.ID]
		}
		q.Questions = append(q.Questions, question)
	}
	return q, nil
}
func (s Server) Latest(ctx context.Context, r *pb.Owner) (*pb.Operation, error) {
	id, err := s.Service.Repo.Latest(ctx, r.UserId)
	if err != nil {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return &pb.Operation{Id: id}, nil
}
func (s Server) Current(context.Context, *pb.Empty) (*pb.Questionnaire, error) {
	return &pb.Questionnaire{Id: "saya-demo", Version: 1, Disclaimer: "Демонстрационный добровольный опрос; не валидированная оценка риска. Не вводите реальные кризисные данные.", Questions: []*pb.Question{{Id: "immediate_threat", Label: "Демонстрация: сообщена непосредственная угроза?"}, {Id: "information_requested", Label: "Демонстрация: нужна информация о поддержке?"}}}, nil
}
func (s Server) Submit(ctx context.Context, v *pb.Submission) (*pb.Operation, error) {
	id, e := s.Service.Submit(ctx, domain.Submission{UserID: v.UserId, QuestionnaireID: v.QuestionnaireId, Version: v.Version, QuestionFocus: v.QuestionFocus, Responses: v.Responses, Ratings: v.Ratings, Summary: v.Summary, Needs: v.Needs, Urgency: v.Urgency, Support: v.Support, Priority: v.Priority, Answers: v.Answers, Consent: v.Consent, ExternalConsent: v.ExternalLlmConsent, IdempotencyKey: v.IdempotencyKey})
	if errors.Is(e, domain.ErrInvalid) {
		return nil, status.Error(codes.InvalidArgument, "invalid demonstration submission")
	}
	if e != nil {
		return nil, status.Error(codes.Internal, "submission failed")
	}
	return &pb.Operation{Id: id, Status: "pending"}, nil
}
func (s Server) Input(ctx context.Context, v *pb.OwnedID) (*pb.Submission, error) {
	data, e := s.Service.Repo.Input(ctx, v.Id, v.UserId)
	// Assessment removes a result whose submission is gone, so only a missing
	// submission may be reported as such.
	if errors.Is(e, domain.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "submission unavailable")
	}
	if e != nil {
		return nil, status.Error(codes.Internal, "lookup failed")
	}
	return &pb.Submission{UserId: data.UserID, QuestionnaireId: data.QuestionnaireID, Version: data.Version, QuestionFocus: data.QuestionFocus, Responses: data.Responses, Ratings: data.Ratings, Summary: data.Summary, Needs: data.Needs, Urgency: data.Urgency, Support: data.Support, Priority: data.Priority, Answers: data.Answers, Consent: data.Consent, ExternalLlmConsent: data.ExternalConsent, IdempotencyKey: data.IdempotencyKey}, nil
}

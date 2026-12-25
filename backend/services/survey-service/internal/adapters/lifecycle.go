package adapters

import (
	"context"
	"encoding/json"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "saya/contracts/workflow/v1"
	"saya/survey-service/internal/domain"
)

func (r Repository) Export(ctx context.Context, user string) ([]domain.Saved, error) {
	items := []domain.Saved{}
	e := r.DB.SelectContext(ctx, &items, "SELECT id,created_at,payload-'user_id'-'idempotency_key' AS answers FROM submissions WHERE user_id=$1 ORDER BY created_at,id", user)
	return items, e
}

// Delete succeeds when the submission is already gone, so a caller can repeat it.
func (r Repository) Delete(ctx context.Context, id, user string) error {
	return r.remove(ctx, "id=$1 AND user_id=$2", id, user)
}

func (r Repository) Erase(ctx context.Context, user string) error {
	return r.remove(ctx, "user_id=$1", user)
}

// Purge deletes submissions whose retention period is over.
func (r Repository) Purge(ctx context.Context, age time.Duration) error {
	return r.remove(ctx, "created_at<now()-make_interval(secs=>$1)", age.Seconds())
}

func (r Repository) remove(ctx context.Context, condition string, args ...any) error {
	_, e := r.DB.ExecContext(ctx, `WITH gone AS (DELETE FROM submissions WHERE `+condition+` RETURNING id)
 DELETE FROM outbox WHERE payload->>'operation_id' IN (SELECT id::text FROM gone)`, args...)
	return e
}

func (s Server) Export(ctx context.Context, in *pb.Owner) (*pb.PersonalData, error) {
	items, e := s.Service.Repo.Export(ctx, in.UserId)
	if e != nil {
		return nil, status.Error(codes.Internal, "export failed")
	}
	body, e := json.Marshal(items)
	if e != nil {
		return nil, status.Error(codes.Internal, "export failed")
	}
	return &pb.PersonalData{Json: body}, nil
}
func (s Server) Delete(ctx context.Context, in *pb.OwnedID) (*pb.Empty, error) {
	if e := s.Service.Repo.Delete(ctx, in.Id, in.UserId); e != nil {
		return nil, status.Error(codes.Internal, "deletion failed")
	}
	return &pb.Empty{}, nil
}
func (s Server) Erase(ctx context.Context, in *pb.Owner) (*pb.Empty, error) {
	if e := s.Service.Repo.Erase(ctx, in.UserId); e != nil {
		return nil, status.Error(codes.Internal, "deletion failed")
	}
	return &pb.Empty{}, nil
}

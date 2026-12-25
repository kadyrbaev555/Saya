package assessment

import (
	"context"

	pb "saya/contracts/workflow/v1"
)

// Eraser asks Assessment, which also erases the surveys behind its results.
type Eraser struct{ Client pb.AssessmentClient }

func (e Eraser) Erase(ctx context.Context, user string) error {
	_, err := e.Client.Erase(ctx, &pb.EraseRequest{UserId: user, Account: true})
	return err
}

package platform

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSuperviseRestartsUntilCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan struct{}, 8)
	Supervise(ctx, "test", func(context.Context) error {
		calls <- struct{}{}
		return errors.New("injected outage")
	})
	for i := 0; i < 2; i++ {
		select {
		case <-calls:
		case <-time.After(3 * restartDelay):
			t.Fatal("worker was not restarted")
		}
	}
	cancel()
	time.Sleep(restartDelay + 200*time.Millisecond)
	if len(calls) != 0 {
		t.Fatal("worker survived cancellation")
	}
}

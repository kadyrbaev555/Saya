package platform

import (
	"context"
	"errors"
	"github.com/jmoiron/sqlx"
	"log/slog"
	"saya/messaging"
	"time"
)

const restartDelay = 2 * time.Second

// Supervise restarts fn until ctx ends. A broker outage delays background work
// and leaves the gRPC API of the service available.
func Supervise(ctx context.Context, name string, fn func(context.Context) error) {
	go func() {
		for ctx.Err() == nil {
			if e := fn(ctx); e != nil && ctx.Err() == nil {
				slog.Warn("background worker restarting", "worker", name)
			}
			select {
			case <-ctx.Done():
			case <-time.After(restartDelay):
			}
		}
	}()
}

// Relay publishes outbox events to the queue until the connection is lost.
func Relay(ctx context.Context, db *sqlx.DB, url, queue string) error {
	bus, e := messaging.Open(url, queue)
	if e != nil {
		return e
	}
	defer bus.Close()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if bus.IsClosed() {
				return errors.New("broker connection closed")
			}
			task, cancel := context.WithTimeout(ctx, 10*time.Second)
			e := Deliver(task, db, bus.Publish)
			cancel()
			if e != nil {
				slog.Warn("background delivery pending")
			}
		}
	}
}

// Consume handles queue events until the connection is lost.
func Consume(ctx context.Context, url, queue string, handler func(context.Context, messaging.Event) error) error {
	bus, e := messaging.Open(url, queue)
	if e != nil {
		return e
	}
	defer bus.Close()
	return bus.Consume(ctx, handler)
}

package main

import (
	"context"
	"google.golang.org/grpc"
	"log/slog"
	"os"
	pb "saya/contracts/workflow/v1"
	"saya/platform"
	"saya/survey-service/internal/adapters"
	"saya/survey-service/internal/application"
	"saya/survey-service/internal/bootstrap"
	"saya/survey-service/internal/domain"
	"time"
)

func main() {
	if e := run(); e != nil {
		slog.Error("survey stopped")
		os.Exit(1)
	}
}
func run() error {
	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		return err
	}
	ctx, cancel := platform.Context()
	defer cancel()
	db, e := platform.DB(ctx, cfg.DatabaseURL)
	if e != nil {
		return e
	}
	defer db.Close()
	platform.Supervise(ctx, "outbox", func(c context.Context) error {
		return platform.Relay(c, db, cfg.RabbitURL, "saya.assessment.v1")
	})
	repo := adapters.Repository{DB: db}
	platform.Every(ctx, time.Hour, func(c context.Context) error { return repo.Purge(c, domain.Retention) })
	return platform.Serve(ctx, func(s *grpc.Server) {
		pb.RegisterSurveyServer(s, &adapters.Server{Service: application.Service{Repo: repo}})
	})
}

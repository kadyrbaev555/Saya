package main

import (
	"context"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"log/slog"
	"os"
	"saya/assessment-service/internal/adapters"
	"saya/assessment-service/internal/application"
	"saya/assessment-service/internal/bootstrap"
	"saya/assessment-service/internal/domain"
	pb "saya/contracts/workflow/v1"
	"saya/messaging"
	"saya/platform"
	"time"
)

func main() {
	if e := run(); e != nil {
		slog.Error("assessment stopped")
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
	source, e := grpc.NewClient(cfg.SurveyAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if e != nil {
		return e
	}
	defer source.Close()
	repo := adapters.Repository{DB: db}
	service := application.Service{Repo: repo, Source: adapters.Source{Client: pb.NewSurveyClient(source)}}
	platform.Supervise(ctx, "outbox", func(c context.Context) error {
		return platform.Relay(c, db, cfg.RabbitURL, "saya.ai.v1")
	})
	platform.Supervise(ctx, "assessment consumer", func(c context.Context) error {
		return platform.Consume(c, cfg.RabbitURL, "saya.assessment.v1", func(c context.Context, event messaging.Event) error {
			return service.Start(c, event.OperationID, event.UserID)
		})
	})
	platform.Loop(ctx, func(c context.Context) error {
		return repo.Notify(c, cfg.CentrifugoURL, cfg.CentrifugoAPIKey)
	})
	platform.Loop(ctx, repo.AnnounceDue)
	platform.Loop(ctx, service.Recover)
	platform.Every(ctx, time.Hour, func(c context.Context) error { return repo.Purge(c, domain.Retention) })
	var push *adapters.FCM
	if cfg.FCMCredentials != "" {
		push, e = adapters.NewFCM(ctx, cfg.FCMCredentials)
		if e != nil {
			return e
		}
		platform.Loop(ctx, func(c context.Context) error { return repo.SendDue(c, push) })
	}
	payments, err := adapters.NewTestPayments(repo, cfg.TestMerchant, cfg.TestPaymentKey, cfg.TestPayoutKey, cfg.PaymentCallback)
	if err != nil {
		return err
	}
	if payments != nil {
		platform.Loop(ctx, payments.ProcessPayout)
	}
	return platform.Serve(ctx, func(s *grpc.Server) {
		pb.RegisterAssessmentServer(s, &adapters.Server{Service: service, AppealService: application.AppealService{Store: repo}, Payments: payments, PushAvailable: push != nil})
	})
}

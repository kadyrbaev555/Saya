package main

import (
	"log/slog"
	"os"

	"google.golang.org/grpc"
	pb "saya/contracts/support/v1"
	"saya/platform"
	"saya/support-service/internal/adapters"
	"saya/support-service/internal/application"
	"saya/support-service/internal/bootstrap"
)

func main() {
	if e := run(); e != nil {
		slog.Error("support stopped")
		os.Exit(1)
	}
}
func run() error {
	cfg, e := bootstrap.LoadConfig()
	if e != nil {
		slog.Error("invalid configuration", "error", e)
		return e
	}
	ctx, cancel := platform.Context()
	defer cancel()
	db, e := platform.DB(ctx, cfg.DatabaseURL)
	if e != nil {
		return e
	}
	defer db.Close()
	return platform.Serve(ctx, func(s *grpc.Server) {
		pb.RegisterSupportServer(s, adapters.Server{Service: application.Service{Repo: adapters.Repository{DB: db}}})
	})
}

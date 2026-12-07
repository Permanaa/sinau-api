package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/server"
)

func main() {
	cfg := config.Load()

	srv := server.New(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.Start(); err != nil {
			log.Fatalf("server error: %v", err)
		}
	}()

	log.Printf("listening on %s (env: %s)", cfg.Addr(), cfg.AppEnv)

	<-ctx.Done()
	log.Println("shutting down...")

	if err := srv.Shutdown(context.Background()); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/permanaa/sinau-api/internal/cache"
	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/database"
	"github.com/permanaa/sinau-api/internal/server"
)

func main() {
	cfg := config.Load()

	rdb, err := cache.NewRedis(cfg)
	if err != nil {
		log.Fatalf("redis error: %v", err)
	}
	defer rdb.Close()

	pool, err := database.NewPostgres(cfg)
	if err != nil {
		log.Fatalf("postgres error: %v", err)
	}
	defer pool.Close()

	srv, err := server.New(cfg, rdb, pool)
	if err != nil {
		log.Fatalf("server setup error: %v", err)
	}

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

package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/permanaa/sinau-api/internal/config"
	"github.com/permanaa/sinau-api/internal/router"
	"github.com/permanaa/sinau-api/internal/transport/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Server struct {
	cfg        *config.Config
	httpServer *http.Server
}

func New(cfg *config.Config, rdb *redis.Client, pool *pgxpool.Pool) *Server {
	middlewares := []middleware.Middleware{
		middleware.Recover,
		middleware.Logging,
		middleware.CORSMiddleware().Handler,
	}

	handler := middleware.ApplyMiddleware(
		router.New(cfg, rdb, pool),
		middlewares...,
	)

	return &Server{
		cfg: cfg,
		httpServer: &http.Server{
			Addr:              cfg.Addr(),
			Handler:           handler,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       60 * time.Second,
			ErrorLog:          log.Default(),
		},
	}
}

func (s *Server) Start() error {
	if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return s.httpServer.Shutdown(ctx)
}

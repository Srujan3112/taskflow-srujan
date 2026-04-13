package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"taskflow/backend/internal/config"
	"taskflow/backend/internal/db"
	"taskflow/backend/internal/handlers"
	"taskflow/backend/internal/repo"
	"taskflow/backend/internal/router"
	"taskflow/backend/internal/seed"
)

// Module is the Fx wiring for config, DB, HTTP stack, and lifecycle hooks.
var Module = fx.Options(
	fx.Provide(
		NewLogger,
		config.Load,
		db.NewPool,
		repo.New,
		handlers.NewServer,
		router.NewEngine,
		NewHTTPServer,
	),
)

func NewHTTPServer(lc fx.Lifecycle, log *zap.Logger, cfg *config.Config, pool *pgxpool.Pool, engine *gin.Engine) *http.Server {
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			mPath := os.Getenv("MIGRATIONS_PATH")
			if mPath == "" {
				mPath = "./migrations"
			}
			if err := db.RunMigrations(cfg.DatabaseURL, mPath); err != nil {
				return err
			}
			if cfg.RunSeed {
				sPath := os.Getenv("SEED_PATH")
				if err := seed.Run(ctx, pool, sPath); err != nil {
					return err
				}
			}
			ln, err := net.Listen("tcp", srv.Addr)
			if err != nil {
				return fmt.Errorf("listen %s: %w", srv.Addr, err)
			}
			go func() {
				if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
					log.Error("http server", zap.Error(err))
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			if err := srv.Shutdown(shutdownCtx); err != nil {
				return err
			}
			pool.Close()
			return nil
		},
	})

	return srv
}

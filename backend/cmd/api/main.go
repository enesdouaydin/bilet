// API sunucusu. Calistirma: go run ./cmd/api
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/enesdouaydin/bilet/backend/internal/api"
	"github.com/enesdouaydin/bilet/backend/internal/db"
	"github.com/enesdouaydin/bilet/backend/internal/store"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	// "api healthcheck": distroless imajda curl yok, Docker healthcheck bunu cagirir.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		resp, err := http.Get("http://localhost:8000/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api durdu", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	// Ctrl+C veya "docker stop" (SIGTERM) gelince ctx iptal olur.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, env("DATABASE_URL",
		"postgres://app:app@localhost:5432/tickets?sslmode=disable"))
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := db.Seed(ctx, pool); err != nil {
		return fmt.Errorf("seed: %w", err)
	}

	opt, err := redis.ParseURL(env("REDIS_URL", "redis://localhost:6379/0"))
	if err != nil {
		return fmt.Errorf("REDIS_URL gecersiz: %w", err)
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()

	srv := &http.Server{
		Addr:              ":" + env("PORT", "8000"),
		Handler:           api.New(store.New(pool), rdb, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api dinliyor", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// Graceful shutdown: yeni istek alma, devam edenlerin bitmesini 10 sn bekle.
	log.Info("kapaniyor...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

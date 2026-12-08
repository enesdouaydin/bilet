// Arka plan isci: suresi dolan rezervasyonlari dusurur, outbox'taki e-postalari "gonderir".
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/enesdouaydin/bilet/backend/internal/db"
	"github.com/enesdouaydin/bilet/backend/internal/store"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://app:app@localhost:5432/tickets?sslmode=disable"
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		log.Error("db baglanamadi", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	st := store.New(pool)

	send := func(m store.OutboxMessage) error {
		// Gercek hayatta SMTP / SES cagrisi burada olur.
		log.Info("E-POSTA ->", "topic", m.Topic, "payload", string(m.Payload))
		return nil
	}

	log.Info("worker basladi")
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Info("worker kapaniyor")
			return
		case <-ticker.C:
		}
		if n, err := st.ExpireHolds(ctx); err != nil {
			log.Error("expire hatasi", "err", err)
		} else if n > 0 {
			log.Info("suresi dolan rezervasyonlar dusuruldu", "adet", n)
		}
		if _, err := st.ProcessOutbox(ctx, send); err != nil {
			log.Error("outbox hatasi", "err", err)
		}
	}
}

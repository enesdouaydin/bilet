package db

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL gecersiz: %w", err)
	}
	cfg.MaxConns = 20

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	for range 30 {
		if err = pool.Ping(ctx); err == nil {
			return pool, nil
		}
		time.Sleep(time.Second)
	}
	pool.Close()
	return nil, fmt.Errorf("veritabanina baglanilamadi: %w", err)
}

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schema)
	return err
}

func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	var eventID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO events (name, starts_at) VALUES ($1, $2) RETURNING id`,
		"Demo Konseri", time.Now().UTC().Add(30*24*time.Hour),
	).Scan(&eventID)
	if err != nil {
		return err
	}

	for _, row := range "ABCDEFGHIJ" {
		for n := 1; n <= 10; n++ {
			_, err := tx.Exec(ctx,
				`INSERT INTO seats (event_id, label, status) VALUES ($1, $2, 'available')`,
				eventID, fmt.Sprintf("%c%d", row, n),
			)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// Package store: tum veritabani islemleri. HTTP'den habersizdir;
// hatalari "sentinel" error'lar olarak doner, HTTP katmani bunlari status koduna cevirir.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HoldDuration: bir rezervasyonun odenmeden bekleyebilecegi sure.
const HoldDuration = 10 * time.Minute

var (
	ErrNotFound  = errors.New("bulunamadi")
	ErrSeatTaken = errors.New("koltuk dolu")
	ErrKeyReused = errors.New("idempotency key farkli bir istekle kullanilmis")
	ErrExpired   = errors.New("rezervasyonun suresi doldu")
)

type Event struct {
	ID       int64     `json:"id"`
	Name     string    `json:"name"`
	StartsAt time.Time `json:"starts_at"`
}

type Seat struct {
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

type Reservation struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
	SeatIDs   []int64   `json:"seat_ids"`
}

type ReservationIn struct {
	EventID int64   `json:"event_id"`
	SeatIDs []int64 `json:"seat_ids"`
	Email   string  `json:"email"`
}

// StoredResponse: idempotency icin saklanan (veya yeni uretilen) cevap.
type StoredResponse struct {
	Status int
	Body   []byte
}

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) ListEvents(ctx context.Context) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, starts_at FROM events ORDER BY starts_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

func (s *Store) ListSeats(ctx context.Context, eventID int64) ([]Seat, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, label, status FROM seats WHERE event_id = $1 ORDER BY id`, eventID)
	if err != nil {
		return nil, err
	}
	seats, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Seat])
	if err != nil {
		return nil, err
	}
	if len(seats) == 0 {
		return nil, ErrNotFound
	}
	return seats, nil
}

// CreateReservation koltuklari kilitler ve rezervasyonu olusturur.
// Ayni idempotency key ile tekrar gelen istekte islemi TEKRAR YAPMAZ, kayitli cevabi doner.
func (s *Store) CreateReservation(
	ctx context.Context, key, requestHash string, in ReservationIn,
) (StoredResponse, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StoredResponse{}, err
	}
	defer tx.Rollback(ctx) // hata ile cikilirsa her sey geri alinir

	// 1) Idempotency anahtarini sahiplen. Ayni anahtarla es zamanli ikinci istek,
	//    birinci commit olana kadar bu INSERT'te bekler.
	tag, err := tx.Exec(ctx,
		`INSERT INTO idempotency_keys (key, request_hash) VALUES ($1, $2)
		 ON CONFLICT (key) DO NOTHING`, key, requestHash)
	if err != nil {
		return StoredResponse{}, err
	}
	if tag.RowsAffected() == 0 {
		var hash string
		var status *int
		var body []byte
		err := tx.QueryRow(ctx,
			`SELECT request_hash, response_status, response_body FROM idempotency_keys WHERE key = $1`,
			key).Scan(&hash, &status, &body)
		if err != nil {
			return StoredResponse{}, err
		}
		if hash != requestHash || status == nil {
			return StoredResponse{}, ErrKeyReused
		}
		return StoredResponse{Status: *status, Body: body}, nil // islemi TEKRAR YAPMA
	}

	// 2) Koltuklari HEP AYNI SIRADA kilitle (deadlock onlemi)
	seatIDs := slices.Clone(in.SeatIDs)
	slices.Sort(seatIDs)
	seatIDs = slices.Compact(seatIDs)

	rows, err := tx.Query(ctx,
		`SELECT status FROM seats
		 WHERE id = ANY($1) AND event_id = $2
		 ORDER BY id
		 FOR UPDATE`, seatIDs, in.EventID)
	if err != nil {
		return StoredResponse{}, err
	}
	statuses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return StoredResponse{}, err
	}
	if len(statuses) != len(seatIDs) {
		return StoredResponse{}, ErrNotFound
	}
	for _, st := range statuses {
		if st != "available" {
			return StoredResponse{}, ErrSeatTaken
		}
	}

	// 3) Rezervasyonu olustur, koltuklari tut
	expires := time.Now().UTC().Add(HoldDuration).Truncate(time.Microsecond)
	var id string
	err = tx.QueryRow(ctx,
		`INSERT INTO reservations (id, event_id, email, status, expires_at)
		 VALUES (gen_random_uuid(), $1, $2, 'pending', $3)
		 RETURNING id::text`, in.EventID, in.Email, expires).Scan(&id)
	if err != nil {
		return StoredResponse{}, err
	}
	_, err = tx.Exec(ctx,
		`UPDATE seats SET status = 'held', reservation_id = $1 WHERE id = ANY($2)`, id, seatIDs)
	if err != nil {
		return StoredResponse{}, err
	}

	// 4) Cevabi idempotency kaydina AYNI transaction icinde yaz
	body, err := json.Marshal(Reservation{
		ID: id, Status: "pending", ExpiresAt: expires, SeatIDs: seatIDs,
	})
	if err != nil {
		return StoredResponse{}, err
	}
	_, err = tx.Exec(ctx,
		`UPDATE idempotency_keys SET response_status = 201, response_body = $2 WHERE key = $1`,
		key, body)
	if err != nil {
		return StoredResponse{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return StoredResponse{}, err
	}
	return StoredResponse{Status: 201, Body: body}, nil
}

// ConfirmReservation sahte odemeyi alir, koltuklari satar ve e-postayi outbox'a yazar.
func (s *Store) ConfirmReservation(ctx context.Context, id string) (Reservation, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Reservation{}, err
	}
	defer tx.Rollback(ctx)

	// Satiri kilitle: worker ayni anda expire etmeye calisirsa SKIP LOCKED ile bizi atlar
	var status, email string
	var expires time.Time
	err = tx.QueryRow(ctx,
		`SELECT status, email, expires_at FROM reservations WHERE id = $1 FOR UPDATE`, id,
	).Scan(&status, &email, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return Reservation{}, ErrNotFound
	}
	if err != nil {
		return Reservation{}, err
	}

	newlyConfirmed := false
	switch {
	case status == "confirmed":
		// dogal idempotency: ikinci onay ayni cevabi doner
	case status == "expired" || !expires.After(time.Now()):
		return Reservation{}, ErrExpired
	default:
		if _, err := tx.Exec(ctx,
			`UPDATE reservations SET status = 'confirmed' WHERE id = $1`, id); err != nil {
			return Reservation{}, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE seats SET status = 'sold' WHERE reservation_id = $1`, id); err != nil {
			return Reservation{}, err
		}
		status = "confirmed"
		newlyConfirmed = true
	}

	rows, err := tx.Query(ctx,
		`SELECT id FROM seats WHERE reservation_id = $1 ORDER BY id`, id)
	if err != nil {
		return Reservation{}, err
	}
	seatIDs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return Reservation{}, err
	}

	if newlyConfirmed {
		// E-postayi GONDERME, outbox'a yaz (ayni transaction)
		payload, _ := json.Marshal(map[string]any{
			"reservation_id": id, "email": email, "seat_ids": seatIDs,
		})
		if _, err := tx.Exec(ctx,
			`INSERT INTO outbox (topic, payload) VALUES ('reservation.confirmed', $1)`,
			payload); err != nil {
			return Reservation{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Reservation{}, err
	}
	return Reservation{ID: id, Status: status, ExpiresAt: expires, SeatIDs: seatIDs}, nil
}

// ExpireHolds suresi dolan rezervasyonlari dusurur ve koltuklari serbest birakir.
func (s *Store) ExpireHolds(ctx context.Context) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id::text FROM reservations
		 WHERE status = 'pending' AND expires_at < now()
		 ORDER BY expires_at
		 LIMIT 100
		 FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}

	if _, err := tx.Exec(ctx,
		`UPDATE seats SET status = 'available', reservation_id = NULL
		 WHERE reservation_id = ANY($1::uuid[])`, ids); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE reservations SET status = 'expired' WHERE id = ANY($1::uuid[])`, ids); err != nil {
		return 0, err
	}
	return len(ids), tx.Commit(ctx)
}

type OutboxMessage struct {
	ID      int64
	Topic   string
	Payload []byte
}

// ProcessOutbox islenmemis mesajlari send ile gonderir ve islendi olarak isaretler.
func (s *Store) ProcessOutbox(ctx context.Context, send func(OutboxMessage) error) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, topic, payload FROM outbox
		 WHERE processed_at IS NULL
		 ORDER BY id
		 LIMIT 50
		 FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return 0, err
	}
	msgs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OutboxMessage])
	if err != nil {
		return 0, err
	}

	for _, m := range msgs {
		if err := send(m); err != nil {
			return 0, err // rollback: mesaj bir sonraki turda tekrar denenir
		}
		if _, err := tx.Exec(ctx,
			`UPDATE outbox SET processed_at = now() WHERE id = $1`, m.ID); err != nil {
			return 0, err
		}
	}
	return len(msgs), tx.Commit(ctx)
}

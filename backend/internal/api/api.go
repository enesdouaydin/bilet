// Package api: HTTP katmani. Istegi dogrular, store'u cagirir, hatayi status koduna cevirir.
package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/mail"
	"regexp"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/enesdouaydin/bilet/backend/internal/store"
)

const eventsCacheKey = "events:v1"

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Server struct {
	store *store.Store
	rdb   *redis.Client
	log   *slog.Logger
}

func New(st *store.Store, rdb *redis.Client, log *slog.Logger) *Server {
	return &Server{store: st, rdb: rdb, log: log}
}

// Handler tum route'lari kaydeder. Go 1.22+ ServeMux "METHOD /yol/{param}" desenini destekler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/events", s.listEvents)
	mux.HandleFunc("GET /api/events/{id}/seats", s.listSeats)
	mux.HandleFunc("POST /api/reservations", s.createReservation)
	mux.HandleFunc("POST /api/reservations/{id}/confirm", s.confirmReservation)
	return s.logRequests(mux)
}

// ---------- yardimcilar ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError: frontend her hatada {"detail": "..."} bekliyor.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"detail": msg})
}

func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("beklenmeyen hata", "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "sunucu hatasi")
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Info("istek", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

// ---------- handler'lar ----------

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// listEvents: cache-aside. Redis cokerse (fail-open) dogrudan DB'den okur.
func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if cached, err := s.rdb.Get(ctx, eventsCacheKey).Bytes(); err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Cache", "HIT")
		_, _ = w.Write(cached)
		return
	} else if !errors.Is(err, redis.Nil) {
		s.log.Warn("redis okunamadi, DB'ye dusuluyor", "err", err)
	}

	events, err := s.store.ListEvents(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	body, _ := json.Marshal(events)
	// TTL'e rastgele 0-9 sn ekle: tum anahtarlar ayni anda dusmesin (cache stampede)
	ttl := 30*time.Second + time.Duration(rand.IntN(10))*time.Second
	if err := s.rdb.Set(ctx, eventsCacheKey, body, ttl).Err(); err != nil {
		s.log.Warn("redis yazilamadi", "err", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache", "MISS")
	_, _ = w.Write(body)
}

// listSeats: koltuklar ASLA cache'lenmez, durum saniyeler icinde degisir.
func (s *Server) listSeats(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "etkinlik bulunamadi")
		return
	}
	seats, err := s.store.ListSeats(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "etkinlik bulunamadi")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, seats)
}

func validate(in store.ReservationIn) string {
	if in.EventID <= 0 {
		return "event_id gerekli"
	}
	if len(in.SeatIDs) < 1 || len(in.SeatIDs) > 6 {
		return "1 ile 6 arasi koltuk secilmeli"
	}
	for _, id := range in.SeatIDs {
		if id <= 0 {
			return "gecersiz koltuk id"
		}
	}
	if _, err := mail.ParseAddress(in.Email); err != nil || len(in.Email) > 254 {
		return "gecersiz e-posta"
	}
	return ""
}

func (s *Server) createReservation(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if len(key) < 8 || len(key) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "Idempotency-Key header'i gerekli (8-100 karakter)")
		return
	}

	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	dec.DisallowUnknownFields()
	var in store.ReservationIn
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "gecersiz JSON: "+err.Error())
		return
	}
	if msg := validate(in); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}

	// Ayni anahtar + farkli govde = hata. Bunu anlamak icin govdenin parmak izini sakliyoruz.
	canonical, _ := json.Marshal(in)
	sum := sha256.Sum256(canonical)
	hash := hex.EncodeToString(sum[:])

	resp, err := s.store.CreateReservation(r.Context(), key, hash, in)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "koltuk veya etkinlik bulunamadi")
	case errors.Is(err, store.ErrSeatTaken):
		writeError(w, http.StatusConflict, "secilen koltuklardan en az biri artik musait degil")
	case errors.Is(err, store.ErrKeyReused):
		writeError(w, http.StatusUnprocessableEntity, "bu Idempotency-Key farkli bir istekle kullanilmis")
	case err != nil:
		s.internalError(w, r, err)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Body)
	}
}

func (s *Server) confirmReservation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidRe.MatchString(id) {
		writeError(w, http.StatusNotFound, "rezervasyon bulunamadi")
		return
	}
	res, err := s.store.ConfirmReservation(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "rezervasyon bulunamadi")
	case errors.Is(err, store.ErrExpired):
		writeError(w, http.StatusGone, "rezervasyonun suresi doldu, koltuklar serbest birakildi")
	case err != nil:
		s.internalError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

// Ping: main'deki healthcheck icin kullanilmiyor ama testlerde ise yarar.
func (s *Server) Ping(ctx context.Context) error { return s.rdb.Ping(ctx).Err() }

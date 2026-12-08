-- Gun 1: tablolar uygulama acilisinda olusturulur (IF NOT EXISTS).
-- Gun 2'de bu dosyanin yerini migration'lar alacak.

CREATE TABLE IF NOT EXISTS events (
    id        BIGSERIAL PRIMARY KEY,
    name      VARCHAR(200) NOT NULL,
    starts_at TIMESTAMPTZ  NOT NULL
);

CREATE TABLE IF NOT EXISTS reservations (
    id         UUID PRIMARY KEY,
    event_id   BIGINT       NOT NULL REFERENCES events (id),
    email      VARCHAR(320) NOT NULL,
    status     VARCHAR(20)  NOT NULL CHECK (status IN ('pending', 'confirmed', 'expired')),
    expires_at TIMESTAMPTZ  NOT NULL,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- Worker sadece pending olanlari tarar: kucuk ve hizli bir partial index
CREATE INDEX IF NOT EXISTS ix_reservations_pending_expires
    ON reservations (expires_at) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS seats (
    id             BIGSERIAL PRIMARY KEY,
    event_id       BIGINT      NOT NULL REFERENCES events (id),
    label          VARCHAR(10) NOT NULL,
    status         VARCHAR(20) NOT NULL CHECK (status IN ('available', 'held', 'sold')),
    reservation_id UUID REFERENCES reservations (id),
    UNIQUE (event_id, label)
);

CREATE INDEX IF NOT EXISTS ix_seats_reservation ON seats (reservation_id);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key             VARCHAR(100) PRIMARY KEY,
    request_hash    CHAR(64)     NOT NULL,
    response_status INT,
    response_body   JSONB,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS outbox (
    id           BIGSERIAL PRIMARY KEY,
    topic        VARCHAR(100) NOT NULL,
    payload      JSONB        NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS ix_outbox_unprocessed ON outbox (id) WHERE processed_at IS NULL;
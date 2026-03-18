CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TYPE booking_status AS ENUM (
    'CONFIRMED',
    'CANCELLED'
);

CREATE TABLE bookings (
    id               UUID           PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID           NOT NULL,
    flight_id        UUID           NOT NULL,
    passenger_name   VARCHAR(255)   NOT NULL,
    passenger_email  VARCHAR(255)   NOT NULL,
    seat_count       INT            NOT NULL CHECK (seat_count > 0),
    total_price      BIGINT         NOT NULL CHECK (total_price > 0),
    status           booking_status NOT NULL DEFAULT 'CONFIRMED',
    created_at       TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_bookings_user_id ON bookings(user_id);

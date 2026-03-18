CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TYPE flight_status AS ENUM (
    'SCHEDULED',
    'DEPARTED',
    'CANCELLED',
    'COMPLETED'
);

CREATE TYPE reservation_status AS ENUM (
    'ACTIVE',
    'RELEASED',
    'EXPIRED'
);

CREATE TABLE flights (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    flight_number   VARCHAR(10) NOT NULL,
    departure_date  DATE        NOT NULL,
    airline         VARCHAR(100) NOT NULL,
    origin          CHAR(3)     NOT NULL,
    destination     CHAR(3)     NOT NULL,
    departure_at    TIMESTAMPTZ NOT NULL,
    arrival_at      TIMESTAMPTZ NOT NULL,
    total_seats     INT         NOT NULL CHECK (total_seats > 0),
    available_seats INT         NOT NULL CHECK (available_seats >= 0),
    price_cents     BIGINT      NOT NULL CHECK (price_cents > 0),
    status          flight_status NOT NULL DEFAULT 'SCHEDULED',
    CONSTRAINT flights_number_date_unique UNIQUE (flight_number, departure_date),
    CONSTRAINT available_lte_total CHECK (available_seats <= total_seats)
);

CREATE TABLE seat_reservations (
    id          UUID              PRIMARY KEY DEFAULT gen_random_uuid(),
    flight_id   UUID              NOT NULL REFERENCES flights(id),
    booking_id  UUID              NOT NULL UNIQUE,
    seat_count  INT               NOT NULL CHECK (seat_count > 0),
    status      reservation_status NOT NULL DEFAULT 'ACTIVE'
);

CREATE INDEX idx_seat_reservations_flight_id ON seat_reservations(flight_id);

# ER-диаграмма (3NF)

```mermaid
erDiagram
    %% ── Flight Service DB ───────────────────────────────────────────────────
    flights {
        uuid        id              PK
        varchar     flight_number   "NOT NULL"
        date        departure_date  "NOT NULL"
        varchar     airline         "NOT NULL"
        char3       origin          "NOT NULL, IATA"
        char3       destination     "NOT NULL, IATA"
        timestamptz departure_at    "NOT NULL"
        timestamptz arrival_at      "NOT NULL"
        int         total_seats     "NOT NULL, CHECK > 0"
        int         available_seats "NOT NULL, CHECK >= 0, <= total_seats"
        bigint      price_cents     "NOT NULL, CHECK > 0"
        enum        status          "SCHEDULED|DEPARTED|CANCELLED|COMPLETED"
    }

    seat_reservations {
        uuid id         PK
        uuid flight_id  FK
        uuid booking_id "NOT NULL, UNIQUE — idempotency key"
        int  seat_count "NOT NULL, CHECK > 0"
        enum status     "ACTIVE|RELEASED|EXPIRED"
    }

    %% ── Booking Service DB ──────────────────────────────────────────────────
    bookings {
        uuid        id               PK
        uuid        user_id          "NOT NULL, INDEX"
        uuid        flight_id        "NOT NULL, logical ref → flights.id"
        varchar     passenger_name   "NOT NULL"
        varchar     passenger_email  "NOT NULL"
        int         seat_count       "NOT NULL, CHECK > 0"
        bigint      total_price      "NOT NULL, CHECK > 0, cents snapshot"
        enum        status           "CONFIRMED|CANCELLED"
        timestamptz created_at       "NOT NULL, DEFAULT NOW()"
    }

    %% ── Связи ───────────────────────────────────────────────────────────────
    flights         ||--o{ seat_reservations : "has reservations"
    bookings        }o--||  flights           : "references (cross-service, no FK)"
    bookings        ||--||  seat_reservations : "booking_id (cross-service, no FK)"
```

**Ограничения:**
- `flights`: `UNIQUE(flight_number, departure_date)` — один рейс в день
- `flights`: `CHECK(available_seats <= total_seats)`
- `seat_reservations`: `UNIQUE(booking_id)` — одно бронирование = одна резервация
- `bookings.flight_id` и `bookings.id → seat_reservations.booking_id` — логические cross-service ссылки без физических FK (разные PostgreSQL инстансы)

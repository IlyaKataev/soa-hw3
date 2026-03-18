-- name: GetFlightByID :one
SELECT * FROM flights WHERE id = $1;

-- name: GetFlightByIDForUpdate :one
SELECT * FROM flights WHERE id = $1 FOR UPDATE;

-- name: SearchFlights :many
SELECT * FROM flights
WHERE origin = $1
  AND destination = $2
  AND status = 'SCHEDULED'
  AND ($3::date IS NULL OR departure_date = $3::date)
ORDER BY departure_at;

-- name: UpdateAvailableSeats :exec
UPDATE flights SET available_seats = available_seats - $2 WHERE id = $1;

-- name: RestoreAvailableSeats :exec
UPDATE flights SET available_seats = available_seats + $2 WHERE id = $1;

-- name: CreateReservation :one
INSERT INTO seat_reservations (flight_id, booking_id, seat_count, status)
VALUES ($1, $2, $3, 'ACTIVE')
RETURNING *;

-- name: GetReservationByBookingID :one
SELECT * FROM seat_reservations WHERE booking_id = $1;

-- name: ReleaseReservation :one
UPDATE seat_reservations
SET status = 'RELEASED'
WHERE booking_id = $1 AND status = 'ACTIVE'
RETURNING *;

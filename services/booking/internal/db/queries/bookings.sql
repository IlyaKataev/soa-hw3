-- name: CreateBooking :one
INSERT INTO bookings (id, user_id, flight_id, passenger_name, passenger_email, seat_count, total_price, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'CONFIRMED')
RETURNING *;

-- name: GetBookingByID :one
SELECT * FROM bookings WHERE id = $1;

-- name: GetBookingsByUserID :many
SELECT * FROM bookings WHERE user_id = $1 ORDER BY created_at DESC;

-- name: CancelBooking :one
UPDATE bookings
SET status = 'CANCELLED'
WHERE id = $1 AND status = 'CONFIRMED'
RETURNING *;

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	db "hw3/flight/internal/generated/db"
	pb "hw3/gen/flight/v1"

	"hw3/flight/internal/cache"
)

type FlightService struct {
	pool  *pgxpool.Pool
	q     *db.Queries
	cache *cache.Client
}

func New(pool *pgxpool.Pool, cache *cache.Client) *FlightService {
	return &FlightService{pool: pool, q: db.New(pool), cache: cache}
}

// ── SearchFlights ─────────────────────────────────────────────────────────────

func (s *FlightService) SearchFlights(ctx context.Context, origin, destination, date string) ([]*pb.Flight, error) {
	if raw, ok := s.cache.GetSearch(ctx, origin, destination, date); ok {
		var flights []*pb.Flight
		if err := json.Unmarshal(raw, &flights); err == nil {
			return flights, nil
		}
	}

	var pgDate pgtype.Date
	if date != "" {
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid date format, expected YYYY-MM-DD: %v", err)
		}
		pgDate = pgtype.Date{Time: t, Valid: true}
	}

	rows, err := s.q.SearchFlights(ctx, db.SearchFlightsParams{
		Origin:      origin,
		Destination: destination,
		Column3:     pgDate,
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "search flights: %v", err)
	}

	flights := make([]*pb.Flight, 0, len(rows))
	for _, r := range rows {
		flights = append(flights, dbFlightToProto(r))
	}

	s.cache.SetSearch(ctx, origin, destination, date, flights)
	return flights, nil
}

// ── GetFlight ─────────────────────────────────────────────────────────────────

func (s *FlightService) GetFlight(ctx context.Context, flightID string) (*pb.Flight, error) {
	if raw, ok := s.cache.GetFlight(ctx, flightID); ok {
		var f pb.Flight
		if err := json.Unmarshal(raw, &f); err == nil {
			return &f, nil
		}
	}

	uuid, err := parseUUID(flightID)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid flight_id: %v", err)
	}

	row, err := s.q.GetFlightByID(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, status.Errorf(codes.NotFound, "flight %s not found", flightID)
		}
		return nil, status.Errorf(codes.Internal, "get flight: %v", err)
	}

	f := dbFlightToProto(row)
	s.cache.SetFlight(ctx, flightID, f)
	return f, nil
}

// ── ReserveSeats ──────────────────────────────────────────────────────────────

func (s *FlightService) ReserveSeats(ctx context.Context, flightID, bookingID string, seatCount int32) (string, error) {
	if seatCount <= 0 {
		return "", status.Errorf(codes.InvalidArgument, "seat_count must be > 0")
	}

	flightUUID, err := parseUUID(flightID)
	if err != nil {
		return "", status.Errorf(codes.InvalidArgument, "invalid flight_id: %v", err)
	}
	bookingUUID, err := parseUUID(bookingID)
	if err != nil {
		return "", status.Errorf(codes.InvalidArgument, "invalid booking_id: %v", err)
	}

	var reservationID string

	txErr := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		// Idempotency: return existing reservation if booking_id already used.
		existing, err := q.GetReservationByBookingID(ctx, bookingUUID)
		if err == nil {
			reservationID = uuidToString(existing.ID)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing reservation: %w", err)
		}

		// Lock the flight row to prevent race conditions.
		flight, err := q.GetFlightByIDForUpdate(ctx, flightUUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return status.Errorf(codes.NotFound, "flight %s not found", flightID)
			}
			return fmt.Errorf("lock flight: %w", err)
		}

		if flight.AvailableSeats < seatCount {
			return status.Errorf(codes.ResourceExhausted,
				"not enough seats: available %d, requested %d",
				flight.AvailableSeats, seatCount)
		}

		if err := q.UpdateAvailableSeats(ctx, db.UpdateAvailableSeatsParams{
			ID:             flightUUID,
			AvailableSeats: seatCount,
		}); err != nil {
			return fmt.Errorf("update seats: %w", err)
		}

		reservation, err := q.CreateReservation(ctx, db.CreateReservationParams{
			FlightID:  flightUUID,
			BookingID: bookingUUID,
			SeatCount: seatCount,
		})
		if err != nil {
			return fmt.Errorf("create reservation: %w", err)
		}

		reservationID = uuidToString(reservation.ID)
		return nil
	})

	if txErr != nil {
		// Preserve gRPC status codes from business errors.
		if _, ok := status.FromError(txErr); ok {
			return "", txErr
		}
		return "", status.Errorf(codes.Internal, "reserve seats transaction: %v", txErr)
	}

	// Invalidate cache after mutation.
	s.cache.DeleteFlight(ctx, flightID)
	s.cache.InvalidateSearch(ctx)

	return reservationID, nil
}

// ── ReleaseReservation ────────────────────────────────────────────────────────

func (s *FlightService) ReleaseReservation(ctx context.Context, bookingID string) error {
	bookingUUID, err := parseUUID(bookingID)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "invalid booking_id: %v", err)
	}

	var releasedFlightID string

	txErr := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		reservation, err := q.ReleaseReservation(ctx, bookingUUID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return status.Errorf(codes.NotFound, "active reservation for booking %s not found", bookingID)
			}
			return fmt.Errorf("release reservation: %w", err)
		}

		releasedFlightID = uuidToString(reservation.FlightID)

		if err := q.RestoreAvailableSeats(ctx, db.RestoreAvailableSeatsParams{
			ID:             reservation.FlightID,
			AvailableSeats: reservation.SeatCount,
		}); err != nil {
			return fmt.Errorf("restore seats: %w", err)
		}

		return nil
	})

	if txErr != nil {
		if _, ok := status.FromError(txErr); ok {
			return txErr
		}
		return status.Errorf(codes.Internal, "release reservation transaction: %v", txErr)
	}

	s.cache.DeleteFlight(ctx, releasedFlightID)
	s.cache.InvalidateSearch(ctx)

	return nil
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func dbFlightToProto(f db.Flight) *pb.Flight {
	return &pb.Flight{
		Id:             uuidToString(f.ID),
		FlightNumber:   f.FlightNumber,
		Airline:        f.Airline,
		Origin:         f.Origin,
		Destination:    f.Destination,
		DepartureAt:    timestamppb.New(f.DepartureAt.Time),
		ArrivalAt:      timestamppb.New(f.ArrivalAt.Time),
		TotalSeats:     f.TotalSeats,
		AvailableSeats: f.AvailableSeats,
		PriceCents:     f.PriceCents,
		Status:         dbStatusToProto(f.Status),
	}
}

func dbStatusToProto(s string) pb.FlightStatus {
	switch s {
	case "SCHEDULED":
		return pb.FlightStatus_FLIGHT_STATUS_SCHEDULED
	case "DEPARTED":
		return pb.FlightStatus_FLIGHT_STATUS_DEPARTED
	case "CANCELLED":
		return pb.FlightStatus_FLIGHT_STATUS_CANCELLED
	case "COMPLETED":
		return pb.FlightStatus_FLIGHT_STATUS_COMPLETED
	default:
		return pb.FlightStatus_FLIGHT_STATUS_UNSPECIFIED
	}
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	if err := u.Scan(s); err != nil {
		return pgtype.UUID{}, err
	}
	return u, nil
}

func uuidToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}

package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	db "hw3/booking/internal/generated/db"
	"hw3/booking/internal/grpcclient"
	pb "hw3/gen/flight/v1"
)

type BookingService struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	flight pb.FlightServiceClient
}

func New(pool *pgxpool.Pool, flightClient *grpcclient.FlightClient) *BookingService {
	return &BookingService{
		pool:   pool,
		q:      db.New(pool),
		flight: flightClient,
	}
}

type CreateBookingParams struct {
	UserID         string
	FlightID       string
	PassengerName  string
	PassengerEmail string
	SeatCount      int32
}

func (s *BookingService) CreateBooking(ctx context.Context, p CreateBookingParams) (*db.Booking, error) {
	// 1. Get flight info (price snapshot).
	flightResp, err := s.flight.GetFlight(ctx, &pb.GetFlightRequest{FlightId: p.FlightID})
	if err != nil {
		return nil, mapGRPCErr(err)
	}
	flight := flightResp.Flight

	userUUID, err := parseUUID(p.UserID)
	if err != nil {
		return nil, &ValidationError{Field: "user_id", Msg: "invalid UUID"}
	}
	flightUUID, err := parseUUID(p.FlightID)
	if err != nil {
		return nil, &ValidationError{Field: "flight_id", Msg: "invalid UUID"}
	}

	totalPrice := int64(p.SeatCount) * flight.PriceCents

	// 2. Reserve seats first — if this fails, no booking is created.
	bookingUUID := newUUID()
	bookingID := uuidToString(bookingUUID)
	_, err = s.flight.ReserveSeats(ctx, &pb.ReserveSeatsRequest{
		FlightId:  p.FlightID,
		BookingId: bookingID,
		SeatCount: p.SeatCount,
	})
	if err != nil {
		return nil, mapGRPCErr(err)
	}

	// 3. Reservation succeeded — persist the booking with the same UUID.
	booking, err := s.q.CreateBooking(ctx, db.CreateBookingParams{
		ID:             bookingUUID,
		UserID:         userUUID,
		FlightID:       flightUUID,
		PassengerName:  p.PassengerName,
		PassengerEmail: p.PassengerEmail,
		SeatCount:      p.SeatCount,
		TotalPrice:     totalPrice,
	})
	if err != nil {
		// Booking insert failed after successful reservation — release the reservation.
		_, _ = s.flight.ReleaseReservation(ctx, &pb.ReleaseReservationRequest{BookingId: bookingID})
		return nil, fmt.Errorf("insert booking: %w", err)
	}

	return &booking, nil
}

func (s *BookingService) GetBooking(ctx context.Context, id string) (*db.Booking, error) {
	uuid, err := parseUUID(id)
	if err != nil {
		return nil, &ValidationError{Field: "id", Msg: "invalid UUID"}
	}
	b, err := s.q.GetBookingByID(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &NotFoundError{ID: id}
		}
		return nil, err
	}
	return &b, nil
}

func (s *BookingService) ListBookings(ctx context.Context, userID string) ([]db.Booking, error) {
	uuid, err := parseUUID(userID)
	if err != nil {
		return nil, &ValidationError{Field: "user_id", Msg: "invalid UUID"}
	}
	return s.q.GetBookingsByUserID(ctx, uuid)
}

func (s *BookingService) CancelBooking(ctx context.Context, id string) (*db.Booking, error) {
	uuid, err := parseUUID(id)
	if err != nil {
		return nil, &ValidationError{Field: "id", Msg: "invalid UUID"}
	}

	// Check existence and status before cancelling (distinguish 404 vs 409).
	existing, err := s.q.GetBookingByID(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &NotFoundError{ID: id}
		}
		return nil, err
	}
	if existing.Status != "CONFIRMED" {
		return nil, &ConflictError{Msg: "booking already cancelled"}
	}

	// Release reservation in Flight Service.
	_, grpcErr := s.flight.ReleaseReservation(ctx, &pb.ReleaseReservationRequest{BookingId: id})
	if grpcErr != nil {
		st, _ := status.FromError(grpcErr)
		// NOT_FOUND means reservation doesn't exist — still cancel the booking.
		if st.Code() != codes.NotFound {
			return nil, mapGRPCErr(grpcErr)
		}
	}

	b, err := s.q.CancelBooking(ctx, uuid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, &ConflictError{Msg: "booking already cancelled"}
		}
		return nil, err
	}
	return &b, nil
}

func (s *BookingService) SearchFlights(ctx context.Context, origin, destination, date string) ([]*pb.Flight, error) {
	req := &pb.SearchFlightsRequest{Origin: origin, Destination: destination}
	if date != "" {
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			return nil, &ValidationError{Field: "date", Msg: "invalid date format, expected YYYY-MM-DD"}
		}
		req.Date = timestamppb.New(t)
	}
	resp, err := s.flight.SearchFlights(ctx, req)
	if err != nil {
		return nil, mapGRPCErr(err)
	}
	return resp.Flights, nil
}

func (s *BookingService) GetFlight(ctx context.Context, flightID string) (*pb.Flight, error) {
	resp, err := s.flight.GetFlight(ctx, &pb.GetFlightRequest{FlightId: flightID})
	if err != nil {
		return nil, mapGRPCErr(err)
	}
	return resp.Flight, nil
}

// ── Errors ────────────────────────────────────────────────────────────────────

type ValidationError struct {
	Field string
	Msg   string
}

func (e *ValidationError) Error() string { return fmt.Sprintf("validation: %s: %s", e.Field, e.Msg) }

type NotFoundError struct{ ID string }

func (e *NotFoundError) Error() string { return fmt.Sprintf("not found: %s", e.ID) }

type ConflictError struct{ Msg string }

func (e *ConflictError) Error() string { return e.Msg }

type UnavailableError struct{ Msg string }

func (e *UnavailableError) Error() string { return e.Msg }

func mapGRPCErr(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return err
	}
	switch st.Code() {
	case codes.NotFound:
		return &NotFoundError{ID: st.Message()}
	case codes.ResourceExhausted:
		return &ConflictError{Msg: st.Message()}
	case codes.InvalidArgument:
		return &ValidationError{Msg: st.Message()}
	case codes.Unavailable, codes.DeadlineExceeded:
		return &UnavailableError{Msg: st.Message()}
	default:
		return err
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func newUUID() pgtype.UUID {
	var u pgtype.UUID
	u.Valid = true
	if _, err := rand.Read(u.Bytes[:]); err != nil {
		panic(fmt.Sprintf("newUUID: %v", err))
	}
	// Set version 4 and variant bits.
	u.Bytes[6] = (u.Bytes[6] & 0x0f) | 0x40
	u.Bytes[8] = (u.Bytes[8] & 0x3f) | 0x80
	return u
}

func parseUUID(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	return u, u.Scan(s)
}

func uuidToString(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}

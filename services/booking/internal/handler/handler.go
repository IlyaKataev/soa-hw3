package handler

import (
	"context"
	"errors"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	api "hw3/booking/internal/generated/api"
	db "hw3/booking/internal/generated/db"
	"hw3/booking/internal/service"
	pb "hw3/gen/flight/v1"

	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct {
	svc *service.BookingService
}

func New(svc *service.BookingService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) HealthCheck(_ context.Context, _ api.HealthCheckRequestObject) (api.HealthCheckResponseObject, error) {
	return api.HealthCheck200JSONResponse{Status: "ok"}, nil
}

func (h *Handler) SearchFlights(ctx context.Context, req api.SearchFlightsRequestObject) (api.SearchFlightsResponseObject, error) {
	date := ""
	if req.Params.Date != nil {
		date = req.Params.Date.Time.Format("2006-01-02")
	}
	flights, err := h.svc.SearchFlights(ctx, req.Params.Origin, req.Params.Destination, date)
	if err != nil {
		msg := err.Error()
		if isUnavailable(err) {
			return api.SearchFlights503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse{Error: msg}}, nil
		}
		return api.SearchFlights400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: msg}}, nil
	}
	return api.SearchFlights200JSONResponse{Flights: protoFlightsToAPI(flights)}, nil
}

func (h *Handler) GetFlight(ctx context.Context, req api.GetFlightRequestObject) (api.GetFlightResponseObject, error) {
	flight, err := h.svc.GetFlight(ctx, req.Id.String())
	if err != nil {
		msg := err.Error()
		if isNotFound(err) {
			return api.GetFlight404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{Error: msg}}, nil
		}
		return api.GetFlight503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse{Error: msg}}, nil
	}
	return api.GetFlight200JSONResponse(protoFlightToAPI(flight)), nil
}

func (h *Handler) CreateBooking(ctx context.Context, req api.CreateBookingRequestObject) (api.CreateBookingResponseObject, error) {
	body := req.Body
	booking, err := h.svc.CreateBooking(ctx, service.CreateBookingParams{
		UserID:         body.UserId.String(),
		FlightID:       body.FlightId.String(),
		PassengerName:  body.PassengerName,
		PassengerEmail: string(body.PassengerEmail),
		SeatCount:      int32(body.SeatCount),
	})
	if err != nil {
		msg := err.Error()
		switch {
		case isValidation(err):
			return api.CreateBooking400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: msg}}, nil
		case isNotFound(err):
			return api.CreateBooking404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{Error: msg}}, nil
		case isConflict(err):
			return api.CreateBooking409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse{Error: msg}}, nil
		case isUnavailable(err):
			return api.CreateBooking503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse{Error: msg}}, nil
		default:
			return api.CreateBooking400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: msg}}, nil
		}
	}
	return api.CreateBooking201JSONResponse(dbBookingToAPI(booking)), nil
}

func (h *Handler) GetBooking(ctx context.Context, req api.GetBookingRequestObject) (api.GetBookingResponseObject, error) {
	booking, err := h.svc.GetBooking(ctx, req.Id.String())
	if err != nil {
		return api.GetBooking404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{Error: err.Error()}}, nil
	}
	return api.GetBooking200JSONResponse(dbBookingToAPI(booking)), nil
}

func (h *Handler) ListBookings(ctx context.Context, req api.ListBookingsRequestObject) (api.ListBookingsResponseObject, error) {
	bookings, err := h.svc.ListBookings(ctx, req.Params.UserId.String())
	if err != nil {
		return api.ListBookings400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: err.Error()}}, nil
	}
	result := make([]api.BookingResponse, 0, len(bookings))
	for i := range bookings {
		result = append(result, dbBookingToAPI(&bookings[i]))
	}
	return api.ListBookings200JSONResponse{Bookings: result}, nil
}

func (h *Handler) CancelBooking(ctx context.Context, req api.CancelBookingRequestObject) (api.CancelBookingResponseObject, error) {
	booking, err := h.svc.CancelBooking(ctx, req.Id.String())
	if err != nil {
		msg := err.Error()
		switch {
		case isNotFound(err):
			return api.CancelBooking404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{Error: msg}}, nil
		case isConflict(err):
			return api.CancelBooking409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse{Error: msg}}, nil
		default:
			return api.CancelBooking400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{Error: msg}}, nil
		}
	}
	return api.CancelBooking200JSONResponse(dbBookingToAPI(booking)), nil
}

// ── Error type checks ─────────────────────────────────────────────────────────

func isNotFound(err error) bool    { var e *service.NotFoundError; return errors.As(err, &e) }
func isValidation(err error) bool  { var e *service.ValidationError; return errors.As(err, &e) }
func isConflict(err error) bool    { var e *service.ConflictError; return errors.As(err, &e) }
func isUnavailable(err error) bool { var e *service.UnavailableError; return errors.As(err, &e) }

// ── Conversions ───────────────────────────────────────────────────────────────

func protoFlightToAPI(f *pb.Flight) api.FlightResponse {
	var depAt, arrAt time.Time
	if f.DepartureAt != nil {
		depAt = f.DepartureAt.AsTime()
	}
	if f.ArrivalAt != nil {
		arrAt = f.ArrivalAt.AsTime()
	}
	return api.FlightResponse{
		Id:             mustUUID(f.Id),
		FlightNumber:   f.FlightNumber,
		Airline:        f.Airline,
		Origin:         f.Origin,
		Destination:    f.Destination,
		DepartureAt:    depAt,
		ArrivalAt:      arrAt,
		TotalSeats:     int(f.TotalSeats),
		AvailableSeats: int(f.AvailableSeats),
		PriceCents:     f.PriceCents,
		Status:         protoStatusToAPI(f.Status),
	}
}

func protoFlightsToAPI(flights []*pb.Flight) []api.FlightResponse {
	result := make([]api.FlightResponse, 0, len(flights))
	for _, f := range flights {
		result = append(result, protoFlightToAPI(f))
	}
	return result
}

func protoStatusToAPI(s pb.FlightStatus) api.FlightResponseStatus {
	switch s {
	case pb.FlightStatus_FLIGHT_STATUS_SCHEDULED:
		return api.FlightResponseStatusSCHEDULED
	case pb.FlightStatus_FLIGHT_STATUS_DEPARTED:
		return api.FlightResponseStatusDEPARTED
	case pb.FlightStatus_FLIGHT_STATUS_CANCELLED:
		return api.FlightResponseStatusCANCELLED
	case pb.FlightStatus_FLIGHT_STATUS_COMPLETED:
		return api.FlightResponseStatusCOMPLETED
	default:
		return api.FlightResponseStatusSCHEDULED
	}
}

func dbBookingToAPI(b *db.Booking) api.BookingResponse {
	return api.BookingResponse{
		Id:             mustUUID(pgUUIDToString(b.ID)),
		UserId:         mustUUID(pgUUIDToString(b.UserID)),
		FlightId:       mustUUID(pgUUIDToString(b.FlightID)),
		PassengerName:  b.PassengerName,
		PassengerEmail: b.PassengerEmail,
		SeatCount:      int(b.SeatCount),
		TotalPrice:     b.TotalPrice,
		Status:         api.BookingResponseStatus(b.Status),
		CreatedAt:      b.CreatedAt.Time,
	}
}

func mustUUID(s string) openapi_types.UUID {
	var u openapi_types.UUID
	if err := u.UnmarshalText([]byte(s)); err != nil {
		panic(fmt.Sprintf("mustUUID(%q): %v", s, err))
	}
	return u
}

func pgUUIDToString(u pgtype.UUID) string {
	if !u.Valid {
		return "00000000-0000-0000-0000-000000000000"
	}
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		u.Bytes[0:4], u.Bytes[4:6], u.Bytes[6:8], u.Bytes[8:10], u.Bytes[10:16])
}

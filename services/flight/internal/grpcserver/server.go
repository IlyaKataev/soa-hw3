package grpcserver

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"hw3/flight/internal/service"
	pb "hw3/gen/flight/v1"
)

type Server struct {
	pb.UnimplementedFlightServiceServer
	svc *service.FlightService
}

func NewServer(svc *service.FlightService) *Server {
	return &Server{svc: svc}
}

func (s *Server) SearchFlights(ctx context.Context, req *pb.SearchFlightsRequest) (*pb.SearchFlightsResponse, error) {
	if req.Origin == "" || req.Destination == "" {
		return nil, status.Error(codes.InvalidArgument, "origin and destination are required")
	}

	date := ""
	if req.Date != nil {
		date = req.Date.AsTime().Format("2006-01-02")
	}

	flights, err := s.svc.SearchFlights(ctx, req.Origin, req.Destination, date)
	if err != nil {
		return nil, err
	}
	return &pb.SearchFlightsResponse{Flights: flights}, nil
}

func (s *Server) GetFlight(ctx context.Context, req *pb.GetFlightRequest) (*pb.GetFlightResponse, error) {
	if req.FlightId == "" {
		return nil, status.Error(codes.InvalidArgument, "flight_id is required")
	}
	flight, err := s.svc.GetFlight(ctx, req.FlightId)
	if err != nil {
		return nil, err
	}
	return &pb.GetFlightResponse{Flight: flight}, nil
}

func (s *Server) ReserveSeats(ctx context.Context, req *pb.ReserveSeatsRequest) (*pb.ReserveSeatsResponse, error) {
	if req.FlightId == "" || req.BookingId == "" {
		return nil, status.Error(codes.InvalidArgument, "flight_id and booking_id are required")
	}

	reservationID, err := s.svc.ReserveSeats(ctx, req.FlightId, req.BookingId, req.SeatCount)
	if err != nil {
		return nil, err
	}
	return &pb.ReserveSeatsResponse{ReservationId: reservationID}, nil
}

func (s *Server) ReleaseReservation(ctx context.Context, req *pb.ReleaseReservationRequest) (*pb.ReleaseReservationResponse, error) {
	if req.BookingId == "" {
		return nil, status.Error(codes.InvalidArgument, "booking_id is required")
	}
	if err := s.svc.ReleaseReservation(ctx, req.BookingId); err != nil {
		return nil, err
	}
	return &pb.ReleaseReservationResponse{}, nil
}

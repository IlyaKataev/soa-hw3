package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"hw3/booking/internal/config"
	"hw3/booking/internal/grpcclient"
	"hw3/booking/internal/handler"
	"hw3/booking/internal/service"

	api "hw3/booking/internal/generated/api"
)

func main() {
	cfg := config.Load()

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	cb := grpcclient.NewCircuitBreaker(cfg.CBFailureThreshold, cfg.CBOpenTimeout)
	flightClient, err := grpcclient.NewFlightClient(cfg.FlightServiceAddr, cfg.FlightAPIKey, cb, 4, 100*time.Millisecond)
	if err != nil {
		log.Fatalf("grpcclient.New: %v", err)
	}
	defer flightClient.Close()

	svc := service.New(pool, flightClient)
	h := handler.New(svc)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	strictHandler := api.NewStrictHandler(h, nil)
	api.HandlerFromMux(strictHandler, r)

	addr := fmt.Sprintf(":%s", cfg.HTTPPort)
	log.Printf("booking-service listening on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("ListenAndServe: %v", err)
	}
}

package main

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	"hw3/flight/internal/cache"
	"hw3/flight/internal/config"
	"hw3/flight/internal/grpcserver"
	"hw3/flight/internal/service"
	pb "hw3/gen/flight/v1"
)

func main() {
	cfg := config.Load()

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	cacheClient := cache.New(
		cfg.RedisMode,
		cfg.RedisAddr,
		cfg.RedisSentinelAddrs,
		cfg.RedisSentinelMaster,
		cfg.FlightCacheTTL,
		cfg.SearchCacheTTL,
	)
	defer cacheClient.Close()

	auth := grpcserver.NewAuthInterceptor(cfg.APIKey)
	srv := grpc.NewServer(grpc.UnaryInterceptor(auth.Unary()))
	pb.RegisterFlightServiceServer(srv, grpcserver.NewServer(service.New(pool, cacheClient)))
	reflection.Register(srv)

	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	log.Printf("flight-service listening on :%s", cfg.GRPCPort)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}

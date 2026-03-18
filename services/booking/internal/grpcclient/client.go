package grpcclient

import (
	"context"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	pb "hw3/gen/flight/v1"
)

// apiKeyCredentials attaches x-api-key to every outgoing RPC call.
type apiKeyCredentials struct {
	apiKey string
}

func (a apiKeyCredentials) GetRequestMetadata(_ context.Context, _ ...string) (map[string]string, error) {
	return map[string]string{"x-api-key": a.apiKey}, nil
}

func (apiKeyCredentials) RequireTransportSecurity() bool { return false }

// FlightClient wraps the generated gRPC stub.
type FlightClient struct {
	pb.FlightServiceClient
	conn *grpc.ClientConn
}

func NewFlightClient(addr, apiKey string, cb *CircuitBreaker, maxRetries int, retryBase time.Duration) (*FlightClient, error) {
	// Chaining: CB (outermost) → Retry → actual call
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(apiKeyCredentials{apiKey: apiKey}),
		grpc.WithChainUnaryInterceptor(
			cb.Interceptor(),
			RetryInterceptor(maxRetries, retryBase),
		),
	}

	conn, err := grpc.NewClient(addr, opts...)
	if err != nil {
		return nil, err
	}
	return &FlightClient{
		FlightServiceClient: pb.NewFlightServiceClient(conn),
		conn:                conn,
	}, nil
}

func (c *FlightClient) Close() error {
	return c.conn.Close()
}

// WithAPIKey returns a context with x-api-key metadata (for manual override if needed).
func WithAPIKey(ctx context.Context, key string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "x-api-key", key)
}

package grpcserver

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type AuthInterceptor struct {
	apiKey string
}

func NewAuthInterceptor(apiKey string) *AuthInterceptor {
	return &AuthInterceptor{apiKey: apiKey}
}

func (a *AuthInterceptor) Unary() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing metadata")
		}
		keys := md.Get("x-api-key")
		if len(keys) == 0 || keys[0] != a.apiKey {
			return nil, status.Error(codes.Unauthenticated, "invalid or missing x-api-key")
		}
		return handler(ctx, req)
	}
}

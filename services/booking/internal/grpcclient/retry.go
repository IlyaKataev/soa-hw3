package grpcclient

import (
	"context"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var retryableCodes = map[codes.Code]bool{
	codes.Unavailable:      true,
	codes.DeadlineExceeded: true,
}

func RetryInterceptor(maxAttempts int, baseDelay time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any,
		cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

		var lastErr error
		delay := baseDelay

		for attempt := 1; attempt <= maxAttempts; attempt++ {
			lastErr = invoker(ctx, method, req, reply, cc, opts...)
			if lastErr == nil {
				return nil
			}

			st, ok := status.FromError(lastErr)
			if !ok || !retryableCodes[st.Code()] {
				return lastErr
			}

			if attempt == maxAttempts {
				break
			}

			log.Printf("[retry] attempt %d/%d for %s failed (%s), retrying in %s",
				attempt, maxAttempts, method, st.Code(), delay)

			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}

			delay *= 2 // exponential backoff
		}

		log.Printf("[retry] all %d attempts exhausted for %s", maxAttempts, method)
		return lastErr
	}
}

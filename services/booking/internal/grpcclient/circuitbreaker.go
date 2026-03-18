package grpcclient

import (
	"context"
	"log"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type cbState int

const (
	stateClosed   cbState = iota // штатная работа
	stateOpen                    // все вызовы сразу fail
	stateHalfOpen                // один пробный вызов
)

func (s cbState) String() string {
	switch s {
	case stateClosed:
		return "CLOSED"
	case stateOpen:
		return "OPEN"
	case stateHalfOpen:
		return "HALF_OPEN"
	default:
		return "UNKNOWN"
	}
}

// CircuitBreaker — конечный автомат с тремя состояниями.
type CircuitBreaker struct {
	mu               sync.Mutex
	state            cbState
	failures         int
	failureThreshold int
	openTimeout      time.Duration
	openedAt         time.Time
	probeInFlight    bool // true пока единственный HALF_OPEN запрос ещё не завершился
}

func NewCircuitBreaker(failureThreshold int, openTimeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		state:            stateClosed,
		failureThreshold: failureThreshold,
		openTimeout:      openTimeout,
	}
}

// Interceptor возвращает unary interceptor, реализующий Circuit Breaker.
// Должен быть ВНЕШНИМ interceptor'ом (оборачивает Retry).
func (cb *CircuitBreaker) Interceptor() grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any,
		cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {

		if err := cb.allowRequest(); err != nil {
			return err
		}

		err := invoker(ctx, method, req, reply, cc, opts...)
		cb.recordResult(err)
		return err
	}
}

// allowRequest проверяет может ли запрос пройти, и при необходимости переходит в HALF_OPEN.
func (cb *CircuitBreaker) allowRequest() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case stateClosed:
		return nil

	case stateOpen:
		if time.Since(cb.openedAt) >= cb.openTimeout {
			cb.transition(stateHalfOpen)
			cb.probeInFlight = true
			return nil
		}
		return status.Errorf(codes.Unavailable, "circuit breaker is OPEN: flight service is temporarily unavailable")

	case stateHalfOpen:
		// Пропускаем только один пробный запрос за раз.
		if cb.probeInFlight {
			return status.Errorf(codes.Unavailable, "circuit breaker is HALF_OPEN: probe request in flight")
		}
		// Предыдущий probe завершился — пропускаем следующий
		cb.probeInFlight = true
		return nil
	}
	return nil
}

// recordResult обновляет состояние CB на основе результата вызова.
func (cb *CircuitBreaker) recordResult(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err == nil {
		// Успех
		if cb.state == stateHalfOpen {
			cb.probeInFlight = false
			cb.transition(stateClosed)
			cb.failures = 0
		} else if cb.state == stateClosed {
			cb.failures = 0
		}
		return
	}

	// Бизнес-ошибки не считаются сбоем инфраструктуры — сервис жив и отвечает
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.NotFound, codes.ResourceExhausted, codes.InvalidArgument,
			codes.AlreadyExists, codes.Unauthenticated:
			if cb.state == stateHalfOpen {
				// Сервис ответил — пробный запрос считается успешным
				cb.probeInFlight = false
				cb.transition(stateClosed)
				cb.failures = 0
			}
			return
		}
	}

	// Сбой
	switch cb.state {
	case stateClosed:
		cb.failures++
		if cb.failures >= cb.failureThreshold {
			cb.transition(stateOpen)
		}
	case stateHalfOpen:
		// Пробный запрос упал — возвращаемся в OPEN
		cb.probeInFlight = false
		cb.transition(stateOpen)
	}
}

func (cb *CircuitBreaker) transition(to cbState) {
	from := cb.state
	cb.state = to
	if to == stateOpen {
		cb.openedAt = time.Now()
	}
	log.Printf("[circuit-breaker] %s → %s", from, to)
}

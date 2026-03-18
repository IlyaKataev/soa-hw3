FROM golang:1.26-alpine AS builder

WORKDIR /workspace

COPY go.work go.work.sum ./
COPY gen/go.mod gen/go.sum ./gen/
COPY services/flight/go.mod services/flight/go.sum ./services/flight/
COPY services/booking/go.mod services/booking/go.sum ./services/booking/

RUN --mount=type=cache,target=/root/go/pkg/mod \
    cd services/flight && go mod download

COPY . .

RUN --mount=type=cache,target=/root/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    cd services/flight && go build -o /flight-service ./cmd/server

FROM alpine:3.23

WORKDIR /app
COPY --from=builder /flight-service /app/flight-service
COPY services/flight/internal/db/migrations /app/migrations

EXPOSE 50051
CMD ["/app/flight-service"]

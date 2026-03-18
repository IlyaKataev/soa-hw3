.PHONY: proto-gen generate up down logs build sqlc-flight sqlc-booking test-e2e

# ── Proto ────────────────────────────────────────────────────────────────────
proto-gen:
	protoc \
		--proto_path=proto \
		--go_out=gen \
		--go_opt=paths=source_relative \
		--go-grpc_out=gen \
		--go-grpc_opt=paths=source_relative \
		flight/v1/flight.proto

# ── sqlc ─────────────────────────────────────────────────────────────────────
sqlc-flight:
	cd services/flight && sqlc generate

sqlc-booking:
	cd services/booking && sqlc generate

# ── oapi-codegen ─────────────────────────────────────────────────────────────
oapi-gen:
	cd services/booking && oapi-codegen --config api/oapi-codegen.yaml api/openapi.yaml

# ── Full codegen (proto + sqlc + oapi) ───────────────────────────────────────
generate: proto-gen sqlc-flight sqlc-booking oapi-gen

# ── Docker Compose ────────────────────────────────────────────────────────────
up:
	docker compose up --build -d --wait

down:
	docker compose down -v

logs:
	docker compose logs -f

build:
	docker compose build

# ── E2E tests ─────────────────────────────────────────────────────────────────
# Runs against the already-running compose stack (make up first).
# To spin up containers automatically, omit BASE_URL.
test-e2e:
	cd tests/e2e && GOWORK=off go test ./... -v -count=10 -timeout=120s -race

# ── go mod tidy (all workspaces) ──────────────────────────────────────────────
tidy:
	go work sync
	cd gen && go mod tidy
	cd services/flight && go mod tidy
	cd services/booking && go mod tidy
	cd tests/e2e && go mod tidy

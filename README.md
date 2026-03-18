# Flight Booking HW3

Распределённая система бронирования авиабилетов: два микросервиса (Booking + Flight), gRPC, Redis Sentinel, Circuit Breaker.

## Quickstart

```bash
make up
```

| URL | Описание |
|-----|---------|
| http://localhost:8080 | Booking Service REST API |
| http://localhost:8081 | Swagger UI |
| http://localhost:5050 | Adminer (DB GUI) |
| localhost:50051 | Flight Service gRPC |

## ER-диаграмма

[docs/er-diagram.md](docs/er-diagram.md)

## Bruno

| Переменная | Значение по умолчанию | Описание |
|---|---|---|
| `base_url` | `http://localhost:8080` | Booking Service |
| `grpc_host` | `localhost:50051` | Flight Service gRPC |
| `api_key` | `changeme` | API ключ |
| `user_id` | `11111111-1111-1111-1111-111111111111` | UUID пользователя |
| `flight_id` | — | Заполнить из ответа Search Flights |
| `booking_id` | — | Заполнить из ответа Create Booking |

### Флоу бронирования

1. `REST / Search Flights` → скопировать `id` нужного рейса → вставить в переменную `flight_id`
2. `REST / Get Flight` → проверить `available_seats` до бронирования
3. `REST / Create Booking` → скопировать `id` из ответа → вставить в `booking_id`
4. `REST / Get Flight` снова → `available_seats` уменьшилось
5. `REST / Get Booking`, `REST / List Bookings` → проверить статус `CONFIRMED`
6. `REST / Cancel Booking` → статус `CANCELLED`, места вернулись
7. `REST / Book Too Many Seats` → 409 Conflict

### Кеш (Redis)

1. `REST / Get Flight` → в логах flight-service: `CACHE MISS`
2. Повторить → `CACHE HIT`
3. `REST / Create Booking` (бронирование этого рейса)
4. `REST / Get Flight` снова → `CACHE MISS` (кеш инвалидирован после ReserveSeats)

### Circuit Breaker

1. `docker compose stop flight-service`
2. Выполнить 5+ запросов `REST / Create Booking` → первые с большим таймаутом, затем мгновенный 503
3. В логах booking-service: `[circuit-breaker] CLOSED → OPEN`
4. `docker compose start flight-service`
5. Ждать ~15 сек, продолжать слать запросы → `OPEN → HALF_OPEN → CLOSED` → 201

### Race condition (SELECT FOR UPDATE)

```bash
make test-e2e
```

`TestConcurrentBooking` запускает `available+3` параллельных горутин на рейс `SU0001` (3 свободных места). Ровно 3 получают 201, остальные — 409. Проверяет корректность `SELECT FOR UPDATE`.

### gRPC напрямую

- `gRPC / SearchFlights` с `x-api-key` → успех
- `gRPC / SearchFlights (no auth)` → `UNAUTHENTICATED`
- `gRPC / GetFlight` → установить `flight_id` из предыдущего шага

## Adminer

Открыть: http://localhost:5050

**Flight DB** — сервер `postgres-flight`, БД `flightdb`, пользователь `flight`, пароль `secret`

**Booking DB** — сервер `postgres-booking`, БД `bookingdb`, пользователь `booking`, пароль `secret`

### SQL запросы

**flightdb:**
```sql
-- Рейсы и доступные места
SELECT id, flight_number, origin, destination, available_seats, total_seats, price_cents
FROM flights
ORDER BY flight_number;

-- Резервации (с названием рейса)
SELECT f.flight_number, sr.booking_id, sr.seat_count, sr.status
FROM seat_reservations sr
JOIN flights f ON f.id = sr.flight_id
ORDER BY sr.status, f.flight_number;
```

**bookingdb:**
```sql
-- Все бронирования
SELECT id, passenger_name, seat_count, total_price, status, created_at
FROM bookings
ORDER BY created_at DESC;
```

## Переменные окружения

| Сервис | Переменная | Default | Описание |
|---|---|---|---|
| flight | `DATABASE_URL` | — | PostgreSQL DSN |
| flight | `GRPC_PORT` | `50051` | gRPC порт |
| flight | `API_KEY` | — | Ожидаемый API ключ |
| flight | `REDIS_MODE` | `standalone` | `standalone` или `sentinel` |
| flight | `REDIS_ADDR` | — | Адрес Redis (standalone) |
| flight | `REDIS_SENTINEL_ADDRS` | — | Адрес Sentinel |
| flight | `REDIS_SENTINEL_MASTER` | `mymaster` | Имя мастера |
| flight | `FLIGHT_TTL` | `5m` | TTL кеша рейса |
| flight | `SEARCH_TTL` | `5m` | TTL кеша поиска |
| booking | `DATABASE_URL` | — | PostgreSQL DSN |
| booking | `HTTP_PORT` | `8080` | HTTP порт |
| booking | `FLIGHT_SERVICE_ADDR` | — | gRPC адрес Flight Service |
| booking | `FLIGHT_API_KEY` | — | API ключ для Flight Service |
| booking | `CB_FAILURE_THRESHOLD` | `5` | Ошибок до открытия CB |
| booking | `CB_OPEN_TIMEOUT` | `15s` | Время в OPEN до HALF_OPEN |

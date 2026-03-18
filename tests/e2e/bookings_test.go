package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookingLifecycle(t *testing.T) {
	r := doGet(t, "/flights?origin=SVO&destination=LED")
	require.Equal(t, 200, r.status)
	list := decode[flightListResponse](t, r)

	su1234 := findFlight(list.Flights, "SU1234")
	require.NotNil(t, su1234, "SU1234 not found")
	initialSeats := su1234.AvailableSeats

	r = doPost(t, "/bookings", createBookingRequest{
		UserID:         "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
		FlightID:       su1234.ID,
		PassengerName:  "Иван Иванов",
		PassengerEmail: "ivan@example.com",
		SeatCount:      2,
	})
	require.Equal(t, 201, r.status, "body: %s", r.body)

	booking := decode[bookingResponse](t, r)
	assert.NotEmpty(t, booking.ID)
	assert.Equal(t, 2, booking.SeatCount)
	assert.Equal(t, int64(900_000), booking.TotalPrice) // 2 × 450 000 cents
	assert.Equal(t, "CONFIRMED", booking.Status)

	// Ensure cleanup even if sub-tests fail
	t.Cleanup(func() { doPost(t, "/bookings/"+booking.ID+"/cancel", nil) })

	t.Run("get by ID", func(t *testing.T) {
		r := doGet(t, "/bookings/"+booking.ID)
		require.Equal(t, 200, r.status)
		got := decode[bookingResponse](t, r)
		assert.Equal(t, booking.ID, got.ID)
		assert.Equal(t, "CONFIRMED", got.Status)
	})

	t.Run("list by user", func(t *testing.T) {
		r := doGet(t, "/bookings?user_id=aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
		require.Equal(t, 200, r.status)
		listed := decode[bookingListResponse](t, r)
		ids := make([]string, len(listed.Bookings))
		for i, b := range listed.Bookings {
			ids[i] = b.ID
		}
		assert.Contains(t, ids, booking.ID)
	})

	t.Run("seats decremented", func(t *testing.T) {
		r := doGet(t, "/flights/"+su1234.ID)
		require.Equal(t, 200, r.status)
		f := decode[flightResponse](t, r)
		assert.Equal(t, initialSeats-2, f.AvailableSeats)
	})

	t.Run("cancel", func(t *testing.T) {
		r := doPost(t, "/bookings/"+booking.ID+"/cancel", nil)
		require.Equal(t, 200, r.status)
		cancelled := decode[bookingResponse](t, r)
		assert.Equal(t, "CANCELLED", cancelled.Status)
	})

	t.Run("seats restored after cancel", func(t *testing.T) {
		r := doGet(t, "/flights/"+su1234.ID)
		require.Equal(t, 200, r.status)
		f := decode[flightResponse](t, r)
		assert.Equal(t, initialSeats, f.AvailableSeats)
	})
}

// TestNotEnoughSeats uses SU0001 (LED→SVO, 2026-04-02) which has only 3 available seats
// to verify 409 Conflict when requesting more seats than available.
func TestNotEnoughSeats(t *testing.T) {
	r := doGet(t, "/flights?origin=LED&destination=SVO")
	require.Equal(t, 200, r.status)
	list := decode[flightListResponse](t, r)

	su0001 := findFlight(list.Flights, "SU0001")
	require.NotNil(t, su0001, "SU0001 not found")
	require.GreaterOrEqual(t, 3, su0001.AvailableSeats, "SU0001 should have ≤3 available seats")

	r = doPost(t, "/bookings", createBookingRequest{
		UserID:         "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb",
		FlightID:       su0001.ID,
		PassengerName:  "Тест Тестов",
		PassengerEmail: "test@example.com",
		SeatCount:      su0001.AvailableSeats + 1,
	})
	require.Equal(t, 409, r.status)
	errBody := decode[errorResponse](t, r)
	assert.NotEmpty(t, errBody.Error)
}

func TestCancelAlreadyCancelled(t *testing.T) {
	r := doGet(t, "/flights?origin=VKO&destination=LED")
	require.Equal(t, 200, r.status)
	list := decode[flightListResponse](t, r)
	require.NotEmpty(t, list.Flights, "VKO→LED flight not found")

	r = doPost(t, "/bookings", createBookingRequest{
		UserID:         "cccccccc-cccc-cccc-cccc-cccccccccccc",
		FlightID:       list.Flights[0].ID,
		PassengerName:  "Тест Тестов",
		PassengerEmail: "test@example.com",
		SeatCount:      1,
	})
	require.Equal(t, 201, r.status)
	booking := decode[bookingResponse](t, r)

	r = doPost(t, "/bookings/"+booking.ID+"/cancel", nil)
	require.Equal(t, 200, r.status)

	// Second cancel must fail
	r = doPost(t, "/bookings/"+booking.ID+"/cancel", nil)
	assert.Equal(t, 409, r.status)
}

func TestGetBookingNotFound(t *testing.T) {
	r := doGet(t, "/bookings/00000000-0000-0000-0000-000000000099")
	assert.Equal(t, 404, r.status)
}

// TestConcurrentBooking проверяет SELECT FOR UPDATE:
// N параллельных запросов на рейс с M доступными местами → ровно M успехов, остальные 409.
func TestConcurrentBooking(t *testing.T) {
	r := doGet(t, "/flights?origin=LED&destination=SVO")
	require.Equal(t, 200, r.status)
	list := decode[flightListResponse](t, r)

	su0001 := findFlight(list.Flights, "SU0001")
	require.NotNil(t, su0001, "SU0001 not found")

	available := su0001.AvailableSeats
	require.Greater(t, available, 0, "SU0001 must have at least 1 seat")

	total := available + 10

	type bookResult struct {
		status int
		id     string
	}
	results := make([]bookResult, total)
	var wg sync.WaitGroup

	for i := range total {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			payload, _ := json.Marshal(createBookingRequest{
				UserID:         fmt.Sprintf("dddddddd-dddd-dddd-dddd-%012d", i),
				FlightID:       su0001.ID,
				PassengerName:  "Конкурент",
				PassengerEmail: "race@example.com",
				SeatCount:      1,
			})
			resp, err := http.Post(baseURL+"/bookings", "application/json", bytes.NewReader(payload)) //nolint:noctx
			if err != nil {
				return
			}
			defer resp.Body.Close()
			results[i].status = resp.StatusCode
			if resp.StatusCode == 201 {
				var b bookingResponse
				json.NewDecoder(resp.Body).Decode(&b) //nolint:errcheck
				results[i].id = b.ID
			}
		}(i)
	}
	wg.Wait()

	successes, conflicts := 0, 0
	var toCancel []string
	for _, res := range results {
		switch res.status {
		case 201:
			successes++
			toCancel = append(toCancel, res.id)
		case 409:
			conflicts++
		}
	}

	t.Cleanup(func() {
		for _, id := range toCancel {
			doPost(t, "/bookings/"+id+"/cancel", nil)
		}
	})

	assert.Equal(t, available, successes, "должно пройти ровно столько запросов, сколько было мест")
	assert.Equal(t, total-available, conflicts, "остальные должны получить 409")
}

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

var baseURL string

type healthResponse struct {
	Status string `json:"status"`
}

type flightResponse struct {
	ID             string `json:"id"`
	FlightNumber   string `json:"flight_number"`
	Airline        string `json:"airline"`
	Origin         string `json:"origin"`
	Destination    string `json:"destination"`
	DepartureAt    string `json:"departure_at"`
	ArrivalAt      string `json:"arrival_at"`
	TotalSeats     int    `json:"total_seats"`
	AvailableSeats int    `json:"available_seats"`
	PriceCents     int64  `json:"price_cents"`
	Status         string `json:"status"`
}

type flightListResponse struct {
	Flights []flightResponse `json:"flights"`
}

type createBookingRequest struct {
	UserID         string `json:"user_id"`
	FlightID       string `json:"flight_id"`
	PassengerName  string `json:"passenger_name"`
	PassengerEmail string `json:"passenger_email"`
	SeatCount      int    `json:"seat_count"`
}

type bookingResponse struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	FlightID       string `json:"flight_id"`
	PassengerName  string `json:"passenger_name"`
	PassengerEmail string `json:"passenger_email"`
	SeatCount      int    `json:"seat_count"`
	TotalPrice     int64  `json:"total_price"`
	Status         string `json:"status"`
	CreatedAt      string `json:"created_at"`
}

type bookingListResponse struct {
	Bookings []bookingResponse `json:"bookings"`
}

type errorResponse struct {
	Error string `json:"error"`
}

func TestMain(m *testing.M) {
	baseURL = os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	client := &http.Client{Timeout: 2 * time.Second}
	for range 30 {
		resp, err := client.Get(baseURL + "/health")
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			os.Exit(m.Run())
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(time.Second)
	}
	fmt.Fprintf(os.Stderr, "booking-service not ready at %s\nRun: docker compose up -d\n", baseURL)
	os.Exit(1)
}

type apiResp struct {
	status int
	body   []byte
}

func doGet(t *testing.T, path string) apiResp {
	t.Helper()
	resp, err := http.Get(baseURL + path) //nolint:noctx
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return apiResp{resp.StatusCode, body}
}

func doPost(t *testing.T, path string, payload any) apiResp {
	t.Helper()
	var bodyReader io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		bodyReader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+path, bodyReader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return apiResp{resp.StatusCode, body}
}

func decode[T any](t *testing.T, r apiResp) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(r.body, &v); err != nil {
		t.Fatalf("decode JSON: %v\nbody: %s", err, r.body)
	}
	return v
}

func findFlight(flights []flightResponse, number string) *flightResponse {
	for i := range flights {
		if flights[i].FlightNumber == number {
			return &flights[i]
		}
	}
	return nil
}
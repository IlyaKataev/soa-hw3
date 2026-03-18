package e2e

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthCheck(t *testing.T) {
	r := doGet(t, "/health")
	require.Equal(t, 200, r.status)
	body := decode[healthResponse](t, r)
	assert.Equal(t, "ok", body.Status)
}

func TestSearchFlights(t *testing.T) {
	t.Run("SVO→LED returns 2 flights", func(t *testing.T) {
		r := doGet(t, "/flights?origin=SVO&destination=LED")
		require.Equal(t, 200, r.status)
		body := decode[flightListResponse](t, r)
		assert.Len(t, body.Flights, 2)
	})

	t.Run("SVO→LED with date filter", func(t *testing.T) {
		r := doGet(t, "/flights?origin=SVO&destination=LED&date=2026-04-01")
		require.Equal(t, 200, r.status)
		body := decode[flightListResponse](t, r)
		assert.Len(t, body.Flights, 2)
	})

	t.Run("SVO→AER returns 1 flight", func(t *testing.T) {
		r := doGet(t, "/flights?origin=SVO&destination=AER")
		require.Equal(t, 200, r.status)
		body := decode[flightListResponse](t, r)
		require.Len(t, body.Flights, 1)
		assert.Equal(t, "U63210", body.Flights[0].FlightNumber)
	})

	t.Run("unknown route returns empty list", func(t *testing.T) {
		r := doGet(t, "/flights?origin=KZN&destination=OVB")
		require.Equal(t, 200, r.status)
		body := decode[flightListResponse](t, r)
		assert.Empty(t, body.Flights)
	})

	t.Run("missing origin returns 400", func(t *testing.T) {
		r := doGet(t, "/flights?destination=LED")
		assert.Equal(t, 400, r.status)
	})
}

func TestGetFlight(t *testing.T) {
	r := doGet(t, "/flights?origin=SVO&destination=LED")
	require.Equal(t, 200, r.status)
	list := decode[flightListResponse](t, r)

	su1234 := findFlight(list.Flights, "SU1234")
	require.NotNil(t, su1234, "SU1234 not found in SVO→LED")

	t.Run("by valid ID", func(t *testing.T) {
		r := doGet(t, "/flights/"+su1234.ID)
		require.Equal(t, 200, r.status)
		f := decode[flightResponse](t, r)
		assert.Equal(t, "SU1234", f.FlightNumber)
		assert.Equal(t, int64(450_000), f.PriceCents)
		assert.Equal(t, 150, f.TotalSeats)
		assert.Equal(t, "SVO", f.Origin)
		assert.Equal(t, "LED", f.Destination)
		assert.Equal(t, "SCHEDULED", f.Status)
	})

	t.Run("non-existent ID returns 404", func(t *testing.T) {
		r := doGet(t, "/flights/00000000-0000-0000-0000-000000000001")
		assert.Equal(t, 404, r.status)
	})
}

package service_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	backend "github.com/manan1979/iot-telemetry-platform/backend"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/database"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi/handlers"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/mqttingest"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/repository"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/service"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/websocket"
)

// TestIngestionReachesRestAndWebSocketClients exercises the full pipeline from
// an MQTT-shaped payload through validation, PostgreSQL and the websocket hub,
// with the broker replaced by a direct call to the ingestion handler.
func TestIngestionReachesRestAndWebSocketClients(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	pool, err := database.Connect(ctx, database.PoolConfig{URL: url, MaxConns: 5, MinConns: 1, ConnectTimeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool, backend.Migrations, logger); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	truncate(t, pool)

	deviceRepo := repository.NewDeviceRepository(pool)
	telemetryRepo := repository.NewTelemetryRepository(pool)

	hub := websocket.NewHub(logger)
	hubCtx, stopHub := context.WithCancel(context.Background())
	defer stopHub()
	go hub.Run(hubCtx)

	ingest := service.NewIngest("test-ns", domain.NewValidator(), telemetryRepo, hub, 5*time.Second, logger)
	devices := service.NewDevices(deviceRepo, telemetryRepo, service.Limits{
		OnlineThreshold: time.Minute,
		DefaultWindow:   time.Hour,
		MaxWindow:       24 * time.Hour,
		DefaultLimit:    1000,
		MaxLimit:        5000,
	})

	server := httptest.NewServer(httpapi.NewRouter(httpapi.Dependencies{
		Devices:        handlers.NewDevices(devices, logger),
		Health:         handlers.NewHealth(pool, ingest, stubMQTT{}, hub, logger),
		WebSocket:      websocket.NewHandler(hub, websocket.Config{PingInterval: time.Second, PongTimeout: 10 * time.Second, WriteTimeout: time.Second, ClientBufferSize: 32}, []string{"*"}, logger),
		AllowedOrigins: []string{"*"},
		Logger:         logger,
	}))
	defer server.Close()

	conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/api/v1/ws", nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	defer conn.Close()

	waitFor(t, func() bool { return hub.ClientCount() == 1 }, "websocket client to register")

	at := time.Now().UTC().Truncate(time.Second)
	payload := []byte(`{"device_id":"sensor-001","timestamp":"` + at.Format(time.RFC3339) +
		`","temperature_c":24.6,"humidity_pct":58.2,"location":{"latitude":12.9716,"longitude":77.5946}}`)

	ingest.Handle(ctx, domain.TelemetryTopic("test-ns", "sensor-001"), payload)
	// A redelivery of the same message must change nothing downstream.
	ingest.Handle(ctx, domain.TelemetryTopic("test-ns", "sensor-001"), payload)

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var event struct {
		Type string `json:"type"`
		Data struct {
			DeviceID     string  `json:"device_id"`
			TemperatureC float64 `json:"temperature_c"`
		} `json:"data"`
	}
	if err := conn.ReadJSON(&event); err != nil {
		t.Fatalf("read live event: %v", err)
	}
	if event.Type != websocket.EventTelemetryUpdate || event.Data.DeviceID != "sensor-001" {
		t.Fatalf("event = %+v", event)
	}

	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if err := conn.ReadJSON(&event); err == nil {
		t.Error("received a second event, want the duplicate to be suppressed")
	}

	resp, err := server.Client().Get(server.URL + "/api/v1/devices")
	if err != nil {
		t.Fatalf("GET devices: %v", err)
	}
	defer resp.Body.Close()

	var fleet struct {
		Data service.Fleet `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&fleet); err != nil {
		t.Fatalf("decode fleet: %v", err)
	}
	if len(fleet.Data.Devices) != 1 {
		t.Fatalf("devices = %+v", fleet.Data.Devices)
	}
	if fleet.Data.Devices[0].Status != domain.StatusOnline {
		t.Errorf("status = %q, want online", fleet.Data.Devices[0].Status)
	}
	if fleet.Data.Summary.AverageTemperature == nil || *fleet.Data.Summary.AverageTemperature != 24.6 {
		t.Errorf("average temperature = %v", fleet.Data.Summary.AverageTemperature)
	}

	history, err := devices.History(ctx, service.HistoryRequest{DeviceID: "sensor-001"})
	if err != nil {
		t.Fatalf("History(): %v", err)
	}
	if len(history.Readings) != 1 {
		t.Fatalf("history = %+v, want exactly one stored reading", history.Readings)
	}
	if !history.Readings[0].Timestamp.Equal(at) {
		t.Errorf("reading timestamp = %v, want %v", history.Readings[0].Timestamp, at)
	}

	stats := ingest.Stats()
	if stats.Accepted != 1 || stats.Duplicates != 1 {
		t.Errorf("stats = %+v, want 1 accepted / 1 duplicate", stats)
	}
}

type stubMQTT struct{}

func (stubMQTT) Stats() mqttingest.Stats { return mqttingest.Stats{Connected: true} }

func truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "TRUNCATE telemetry, devices RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func waitFor(t *testing.T, condition func() bool, what string) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

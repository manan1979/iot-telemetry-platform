package websocket

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	gws "github.com/gorilla/websocket"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testConfig() Config {
	return Config{
		PingInterval:     50 * time.Millisecond,
		PongTimeout:      2 * time.Second,
		WriteTimeout:     time.Second,
		ClientBufferSize: 16,
	}
}

func telemetryFixture(deviceID string) domain.Telemetry {
	return domain.Telemetry{
		DeviceID:     deviceID,
		Timestamp:    time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC),
		TemperatureC: 24.6,
		HumidityPct:  58.2,
		Location:     domain.Location{Latitude: 12.9716, Longitude: 77.5946},
	}
}

// startHub boots a hub plus an httptest server and returns a dial helper.
func startHub(t *testing.T, cfg Config, origins []string) (*Hub, func(t *testing.T) *gws.Conn) {
	t.Helper()

	hub := NewHub(discardLogger())
	ctx, cancel := context.WithCancel(context.Background())

	stopped := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(stopped)
	}()

	server := httptest.NewServer(NewHandler(hub, cfg, origins, discardLogger()))

	t.Cleanup(func() {
		server.Close()
		cancel()
		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Error("hub did not stop after context cancellation")
		}
	})

	dial := func(t *testing.T) *gws.Conn {
		t.Helper()
		conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
		if err != nil {
			t.Fatalf("dial websocket: %v", err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	return hub, dial
}

func waitForClients(t *testing.T, hub *Hub, want int) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if hub.ClientCount() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("ClientCount() = %d, want %d", hub.ClientCount(), want)
}

func TestHubBroadcastsTelemetryToEveryClient(t *testing.T) {
	hub, dial := startHub(t, testConfig(), []string{"*"})

	conns := []*gws.Conn{dial(t), dial(t), dial(t)}
	waitForClients(t, hub, len(conns))

	hub.PublishTelemetry(telemetryFixture("sensor-001"))

	for i, conn := range conns {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))

		var event struct {
			Type string             `json:"type"`
			Data TelemetryEventData `json:"data"`
		}
		if err := conn.ReadJSON(&event); err != nil {
			t.Fatalf("client %d read: %v", i, err)
		}

		if event.Type != EventTelemetryUpdate {
			t.Errorf("client %d type = %q, want %q", i, event.Type, EventTelemetryUpdate)
		}
		if event.Data.DeviceID != "sensor-001" {
			t.Errorf("client %d device_id = %q", i, event.Data.DeviceID)
		}
		if event.Data.Timestamp != "2026-12-01T09:15:00Z" {
			t.Errorf("client %d timestamp = %q", i, event.Data.Timestamp)
		}
		if event.Data.Location.Latitude != 12.9716 {
			t.Errorf("client %d latitude = %v", i, event.Data.Location.Latitude)
		}
	}
}

func TestHubUnregistersClientOnDisconnect(t *testing.T) {
	hub, dial := startHub(t, testConfig(), []string{"*"})

	conn := dial(t)
	waitForClients(t, hub, 1)

	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	waitForClients(t, hub, 0)
}

func TestHubDropsSlowConsumerInsteadOfBlocking(t *testing.T) {
	cfg := testConfig()
	cfg.ClientBufferSize = 1

	hub, dial := startHub(t, cfg, []string{"*"})

	// A reader that never reads cannot be forced to stall through TCP alone, so
	// the backlog is simulated by filling the client's outbound buffer.
	slow := dial(t)
	waitForClients(t, hub, 1)
	_ = slow.SetReadDeadline(time.Now().Add(5 * time.Second))

	for i := 0; i < 500; i++ {
		hub.PublishTelemetry(telemetryFixture("sensor-001"))
	}

	deadline := time.Now().Add(3 * time.Second)
	for hub.ClientCount() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if hub.ClientCount() != 0 {
		t.Fatalf("ClientCount() = %d, want the slow client to be dropped", hub.ClientCount())
	}
	if hub.DroppedCount() == 0 {
		t.Error("DroppedCount() = 0, want the drop to be recorded")
	}
}

func TestHubIsSafeUnderConcurrentClientsAndBroadcasts(t *testing.T) {
	hub, dial := startHub(t, testConfig(), []string{"*"})

	// Connections are dialled from the test goroutine; only the reads and the
	// broadcasts race, which is what the hub has to survive.
	conns := make([]*gws.Conn, 0, 8)
	for i := 0; i < 8; i++ {
		conns = append(conns, dial(t))
	}
	waitForClients(t, hub, len(conns))

	var wg sync.WaitGroup

	for _, conn := range conns {
		wg.Add(1)
		go func(conn *gws.Conn) {
			defer wg.Done()
			_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}(conn)
	}

	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hub.PublishTelemetry(telemetryFixture("sensor-001"))
		}()
	}

	wg.Wait()
}

func TestHubClosesClientsOnShutdown(t *testing.T) {
	hub := NewHub(discardLogger())
	ctx, cancel := context.WithCancel(context.Background())

	stopped := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(stopped)
	}()

	server := httptest.NewServer(NewHandler(hub, testConfig(), []string{"*"}, discardLogger()))
	defer server.Close()

	conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	waitForClients(t, hub, 1)

	cancel()

	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("hub did not stop")
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err == nil {
		t.Error("expected the connection to be closed by the server")
	}

	// Publishing after shutdown must not panic or block.
	hub.PublishTelemetry(telemetryFixture("sensor-001"))
}

func TestHandlerRejectsForeignOrigin(t *testing.T) {
	hub := NewHub(discardLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	server := httptest.NewServer(NewHandler(hub, testConfig(), []string{"http://localhost:5173"}, discardLogger()))
	defer server.Close()

	header := http.Header{}
	header.Set("Origin", "http://evil.example")

	_, resp, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), header)
	if err == nil {
		t.Fatal("dial succeeded, want rejection")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %v, want 403", resp)
	}
}

func TestHandlerAcceptsConfiguredOrigin(t *testing.T) {
	hub := NewHub(discardLogger())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	server := httptest.NewServer(NewHandler(hub, testConfig(), []string{"http://localhost:5173"}, discardLogger()))
	defer server.Close()

	header := http.Header{}
	header.Set("Origin", "http://localhost:5173")

	conn, _, err := gws.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	waitForClients(t, hub, 1)
}

func TestClientReceivesHeartbeatPings(t *testing.T) {
	_, dial := startHub(t, testConfig(), []string{"*"})

	conn := dial(t)

	pinged := make(chan struct{}, 1)
	conn.SetPingHandler(func(string) error {
		select {
		case pinged <- struct{}{}:
		default:
		}
		return conn.WriteControl(gws.PongMessage, nil, time.Now().Add(time.Second))
	})

	go func() {
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	select {
	case <-pinged:
	case <-time.After(2 * time.Second):
		t.Fatal("no ping received within the heartbeat window")
	}
}

func TestEventEncodesAssessmentSchema(t *testing.T) {
	payload, err := NewTelemetryEvent(telemetryFixture("sensor-001")).encode()
	if err != nil {
		t.Fatalf("encode() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if decoded["type"] != "telemetry.update" {
		t.Errorf("type = %v", decoded["type"])
	}

	data, ok := decoded["data"].(map[string]any)
	if !ok {
		t.Fatalf("data is not an object: %v", decoded["data"])
	}
	for _, key := range []string{"device_id", "timestamp", "temperature_c", "humidity_pct", "location"} {
		if _, ok := data[key]; !ok {
			t.Errorf("data missing %q", key)
		}
	}
}

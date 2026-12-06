package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi/handlers"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/mqttingest"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/service"
)

var now = time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type stubDeviceService struct {
	fleet       service.Fleet
	device      domain.DeviceView
	history     service.History
	latest      domain.Telemetry
	latestAll   []domain.Telemetry
	err         error
	panicOnList bool
	lastRequest service.HistoryRequest
}

func (s *stubDeviceService) Fleet(context.Context) (service.Fleet, error) {
	if s.panicOnList {
		panic("boom")
	}
	return s.fleet, s.err
}

func (s *stubDeviceService) Get(context.Context, string) (domain.DeviceView, error) {
	return s.device, s.err
}

func (s *stubDeviceService) History(_ context.Context, req service.HistoryRequest) (service.History, error) {
	s.lastRequest = req
	return s.history, s.err
}

func (s *stubDeviceService) LatestForDevice(context.Context, string) (domain.Telemetry, error) {
	return s.latest, s.err
}

func (s *stubDeviceService) LatestForAllDevices(context.Context) ([]domain.Telemetry, error) {
	return s.latestAll, s.err
}

type stubPinger struct{ err error }

func (s stubPinger) Ping(context.Context) error { return s.err }

type stubIngestStats struct{}

func (stubIngestStats) Stats() service.IngestStats { return service.IngestStats{Accepted: 7} }

type stubMQTTStats struct{ connected bool }

func (s stubMQTTStats) Stats() mqttingest.Stats {
	return mqttingest.Stats{Connected: s.connected, Received: 7}
}

type stubWSStats struct{}

func (stubWSStats) ClientCount() int    { return 2 }
func (stubWSStats) DroppedCount() int64 { return 0 }

func newTestServer(t *testing.T, devices *stubDeviceService, pinger stubPinger, mqttConnected bool) *httptest.Server {
	t.Helper()

	router := NewRouter(Dependencies{
		Devices:        handlers.NewDevices(devices, discardLogger()),
		Health:         handlers.NewHealth(pinger, stubIngestStats{}, stubMQTTStats{connected: mqttConnected}, stubWSStats{}, discardLogger()),
		WebSocket:      http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusSwitchingProtocols) }),
		AllowedOrigins: []string{"http://localhost:5173"},
		Logger:         discardLogger(),
	})

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

func get(t *testing.T, server *httptest.Server, path string) (*http.Response, map[string]any) {
	t.Helper()

	resp, err := server.Client().Get(server.URL + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })

	body := map[string]any{}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("decode %s body %q: %v", path, raw, err)
		}
	}

	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("GET %s Content-Type = %q", path, ct)
	}

	return resp, body
}

func temp(v float64) *float64 { return &v }

func deviceViewFixture() domain.DeviceView {
	lastSeen := now.Add(-time.Second)
	return domain.DeviceView{
		Device: domain.Device{
			DeviceID:        "sensor-001",
			Location:        domain.Location{Latitude: 12.97, Longitude: 77.59},
			LastTemperature: temp(24.6),
			LastHumidity:    temp(58.2),
			LastSeenAt:      &lastSeen,
		},
		Status: domain.StatusOnline,
	}
}

func TestListDevices(t *testing.T) {
	devices := &stubDeviceService{fleet: service.Fleet{
		Devices: []domain.DeviceView{deviceViewFixture()},
		Summary: domain.FleetSummary{TotalDevices: 1, OnlineDevices: 1, AverageTemperature: temp(24.6)},
	}}
	server := newTestServer(t, devices, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("response is not enveloped: %v", body)
	}
	list, ok := data["devices"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("devices = %v", data["devices"])
	}
	device := list[0].(map[string]any)
	if device["device_id"] != "sensor-001" || device["status"] != "online" {
		t.Errorf("device = %v", device)
	}
	if summary := data["summary"].(map[string]any); summary["online_devices"] != float64(1) {
		t.Errorf("summary = %v", summary)
	}
}

func TestGetDevice(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{device: deviceViewFixture()}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices/sensor-001")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if data := body["data"].(map[string]any); data["device_id"] != "sensor-001" {
		t.Errorf("data = %v", data)
	}
}

func TestGetUnknownDeviceReturns404(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{err: domain.ErrDeviceNotFound}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices/sensor-404")

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if errBody := body["error"].(map[string]any); errBody["code"] != "device_not_found" {
		t.Errorf("error = %v", errBody)
	}
}

func TestInvalidDeviceIDReturns400(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{device: deviceViewFixture()}, stubPinger{}, true)

	for _, path := range []string{
		"/api/v1/devices/a",
		"/api/v1/devices/sensor%20001",
		"/api/v1/devices/DROP%20TABLE%20devices/telemetry",
	} {
		resp, body := get(t, server, path)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", path, resp.StatusCode)
			continue
		}
		if errBody := body["error"].(map[string]any); errBody["code"] != "invalid_device_id" {
			t.Errorf("GET %s error = %v", path, errBody)
		}
	}
}

func TestTelemetryHistoryPassesQueryParameters(t *testing.T) {
	devices := &stubDeviceService{history: service.History{
		DeviceID: "sensor-001",
		From:     now.Add(-time.Hour),
		To:       now,
		Readings: []domain.Telemetry{},
	}}
	server := newTestServer(t, devices, stubPinger{}, true)

	resp, _ := get(t, server, "/api/v1/devices/sensor-001/telemetry?from=2026-12-01T08:15:00Z&to=2026-12-01T09:15:00Z&limit=10&offset=5")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	req := devices.lastRequest
	if req.From == nil || !req.From.Equal(now.Add(-time.Hour)) {
		t.Errorf("From = %v", req.From)
	}
	if req.To == nil || !req.To.Equal(now) {
		t.Errorf("To = %v", req.To)
	}
	if req.Limit == nil || *req.Limit != 10 {
		t.Errorf("Limit = %v", req.Limit)
	}
	if req.Offset == nil || *req.Offset != 5 {
		t.Errorf("Offset = %v", req.Offset)
	}
}

func TestTelemetryHistoryWithoutRangeUsesServiceDefaults(t *testing.T) {
	devices := &stubDeviceService{history: service.History{DeviceID: "sensor-001", Readings: []domain.Telemetry{}}}
	server := newTestServer(t, devices, stubPinger{}, true)

	get(t, server, "/api/v1/devices/sensor-001/telemetry")

	if devices.lastRequest.From != nil || devices.lastRequest.To != nil {
		t.Errorf("handler invented a range: %+v", devices.lastRequest)
	}
}

func TestTelemetryHistoryRejectsBadParameters(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, true)

	for _, path := range []string{
		"/api/v1/devices/sensor-001/telemetry?from=yesterday",
		"/api/v1/devices/sensor-001/telemetry?to=2026-13-45T99:99:99Z",
		"/api/v1/devices/sensor-001/telemetry?limit=all",
		"/api/v1/devices/sensor-001/telemetry?offset=-",
	} {
		resp, body := get(t, server, path)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", path, resp.StatusCode)
			continue
		}
		if errBody := body["error"].(map[string]any); errBody["code"] != "invalid_query_parameter" {
			t.Errorf("GET %s error = %v", path, errBody)
		}
	}
}

func TestTelemetryHistoryInvalidRangeReturns400(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{err: domain.ErrInvalidRange}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices/sensor-001/telemetry")

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	if errBody := body["error"].(map[string]any); errBody["code"] != "invalid_range" {
		t.Errorf("error = %v", errBody)
	}
}

func TestLatestEndpoints(t *testing.T) {
	reading := domain.Telemetry{DeviceID: "sensor-001", Timestamp: now, TemperatureC: 24.6, HumidityPct: 58.2}
	server := newTestServer(t, &stubDeviceService{latest: reading, latestAll: []domain.Telemetry{reading}}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices/sensor-001/telemetry/latest")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("device latest status = %d", resp.StatusCode)
	}
	if data := body["data"].(map[string]any); data["device_id"] != "sensor-001" {
		t.Errorf("data = %v", data)
	}

	resp, body = get(t, server, "/api/v1/telemetry/latest")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fleet latest status = %d", resp.StatusCode)
	}
	if list := body["data"].([]any); len(list) != 1 {
		t.Errorf("data = %v", body["data"])
	}
}

func TestHealthReportsComponentState(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/health")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if body["status"] != "ok" {
		t.Errorf("status = %v", body["status"])
	}
	if database := body["database"].(map[string]any); database["status"] != "up" {
		t.Errorf("database = %v", database)
	}
	if mqtt := body["mqtt"].(map[string]any); mqtt["status"] != "connected" {
		t.Errorf("mqtt = %v", mqtt)
	}
}

func TestHealthIsUnavailableWhenDatabaseIsDown(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{err: errors.New("connection refused")}, true)

	resp, body := get(t, server, "/api/v1/health")

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	if body["status"] != "unavailable" {
		t.Errorf("status = %v", body["status"])
	}
}

func TestHealthIsDegradedWhenBrokerIsDisconnected(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, false)

	resp, body := get(t, server, "/api/v1/health")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: a broker outage must not fail the API", resp.StatusCode)
	}
	if body["status"] != "degraded" {
		t.Errorf("status = %v, want degraded", body["status"])
	}
}

func TestCORSAllowsConfiguredOriginOnly(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, true)

	for origin, want := range map[string]string{
		"http://localhost:5173": "http://localhost:5173",
		"http://evil.example":   "",
	} {
		req, err := http.NewRequest(http.MethodOptions, server.URL+"/api/v1/devices", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)

		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatalf("preflight from %s: %v", origin, err)
		}
		_ = resp.Body.Close()

		if got := resp.Header.Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("origin %s: Access-Control-Allow-Origin = %q, want %q", origin, got, want)
		}
	}
}

func TestUnknownRouteAndMethodReturnJSONErrors(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
	if errBody := body["error"].(map[string]any); errBody["code"] != "not_found" {
		t.Errorf("error = %v", errBody)
	}

	req, err := http.NewRequest(http.MethodDelete, server.URL+"/api/v1/devices", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	deleteResp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("DELETE: %v", err)
	}
	defer deleteResp.Body.Close()

	if deleteResp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", deleteResp.StatusCode)
	}
}

func TestPanicIsRecoveredAsInternalError(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{panicOnList: true}, stubPinger{}, true)

	resp, body := get(t, server, "/api/v1/devices")

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	if errBody := body["error"].(map[string]any); errBody["code"] != "internal_error" {
		t.Errorf("error = %v", errBody)
	}
}

func TestHealthAnswersHeadForContainerProbes(t *testing.T) {
	server := newTestServer(t, &stubDeviceService{}, stubPinger{}, true)

	req, err := http.NewRequest(http.MethodHead, server.URL+"/api/v1/health", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatalf("HEAD /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

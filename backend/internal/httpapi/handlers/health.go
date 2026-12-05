package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/mqttingest"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/service"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type IngestStatsProvider interface {
	Stats() service.IngestStats
}

type MQTTStatsProvider interface {
	Stats() mqttingest.Stats
}

type WebSocketStatsProvider interface {
	ClientCount() int
	DroppedCount() int64
}

type Health struct {
	database  Pinger
	ingest    IngestStatsProvider
	mqtt      MQTTStatsProvider
	websocket WebSocketStatsProvider
	startedAt time.Time
	logger    *slog.Logger
}

func NewHealth(database Pinger, ingest IngestStatsProvider, mqtt MQTTStatsProvider, ws WebSocketStatsProvider, logger *slog.Logger) *Health {
	return &Health{
		database:  database,
		ingest:    ingest,
		mqtt:      mqtt,
		websocket: ws,
		startedAt: time.Now(),
		logger:    logger,
	}
}

type healthResponse struct {
	Status    string              `json:"status"`
	UptimeSec float64             `json:"uptime_seconds"`
	Database  componentStatus     `json:"database"`
	MQTT      mqttHealth          `json:"mqtt"`
	WebSocket webSocketHealth     `json:"websocket"`
	Ingest    service.IngestStats `json:"ingest"`
}

type componentStatus struct {
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type mqttHealth struct {
	Status string `json:"status"`
	mqttingest.Stats
}

type webSocketHealth struct {
	Clients       int   `json:"clients"`
	DroppedEvents int64 `json:"dropped_events"`
}

// ServeHTTP reports 503 when the database is unreachable. A disconnected MQTT
// broker is surfaced as degraded but still healthy: the API keeps serving
// history, and paho reconnects on its own.
func (h *Health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	database := componentStatus{Status: "up"}
	status := http.StatusOK
	overall := "ok"

	if err := h.database.Ping(ctx); err != nil {
		database = componentStatus{Status: "down", Error: err.Error()}
		status = http.StatusServiceUnavailable
		overall = "unavailable"
	}

	mqttStats := h.mqtt.Stats()
	mqttStatus := "connected"
	if !mqttStats.Connected {
		mqttStatus = "disconnected"
		if overall == "ok" {
			overall = "degraded"
		}
	}

	writeJSON(w, h.logger, status, healthResponse{
		Status:    overall,
		UptimeSec: time.Since(h.startedAt).Seconds(),
		Database:  database,
		MQTT:      mqttHealth{Status: mqttStatus, Stats: mqttStats},
		WebSocket: webSocketHealth{Clients: h.websocket.ClientCount(), DroppedEvents: h.websocket.DroppedCount()},
		Ingest:    h.ingest.Stats(),
	})
}

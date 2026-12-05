package websocket

import (
	"encoding/json"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

const EventTelemetryUpdate = "telemetry.update"

type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type TelemetryEventData struct {
	DeviceID     string          `json:"device_id"`
	Timestamp    string          `json:"timestamp"`
	TemperatureC float64         `json:"temperature_c"`
	HumidityPct  float64         `json:"humidity_pct"`
	Location     domain.Location `json:"location"`
}

func NewTelemetryEvent(t domain.Telemetry) Event {
	return Event{
		Type: EventTelemetryUpdate,
		Data: TelemetryEventData{
			DeviceID:     t.DeviceID,
			Timestamp:    t.Timestamp.UTC().Format("2006-01-02T15:04:05Z07:00"),
			TemperatureC: t.TemperatureC,
			HumidityPct:  t.HumidityPct,
			Location:     t.Location,
		},
	}
}

func (e Event) encode() ([]byte, error) {
	return json.Marshal(e)
}

package telemetry

import (
	"encoding/json"
	"math"
	"time"
)

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type Reading struct {
	DeviceID     string    `json:"device_id"`
	Timestamp    time.Time `json:"timestamp"`
	TemperatureC float64   `json:"temperature_c"`
	HumidityPct  float64   `json:"humidity_pct"`
	Location     Location  `json:"location"`
}

func (r Reading) MarshalJSON() ([]byte, error) {
	type wire struct {
		DeviceID     string   `json:"device_id"`
		Timestamp    string   `json:"timestamp"`
		TemperatureC float64  `json:"temperature_c"`
		HumidityPct  float64  `json:"humidity_pct"`
		Location     Location `json:"location"`
	}
	return json.Marshal(wire{
		DeviceID:     r.DeviceID,
		Timestamp:    r.Timestamp.UTC().Format(time.RFC3339),
		TemperatureC: r.TemperatureC,
		HumidityPct:  r.HumidityPct,
		Location:     r.Location,
	})
}

func Round(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}

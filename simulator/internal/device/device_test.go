package device

import (
	"encoding/json"
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/manan1979/iot-telemetry-platform/simulator/internal/config"
	"github.com/manan1979/iot-telemetry-platform/simulator/internal/telemetry"
)

func testConfig() config.Config {
	return config.Config{
		DeviceCount:  3,
		DevicePrefix: "sensor",
		Bounds: config.BoundingBox{
			LatMin: 12.89, LatMax: 13.08,
			LonMin: 77.48, LonMax: 77.75,
		},
		Sensor: config.SensorModel{
			TempMin: 15, TempMax: 40, TempDrift: 0.4,
			HumidityMin: 25, HumidityMax: 95, HumidityDrift: 1.2,
		},
	}
}

func TestNewFleetGeneratesUniqueIDsInsideBounds(t *testing.T) {
	cfg := testConfig()
	devices := NewFleet(cfg, 42)

	if len(devices) != cfg.DeviceCount {
		t.Fatalf("len(devices) = %d, want %d", len(devices), cfg.DeviceCount)
	}

	seen := make(map[string]bool, len(devices))
	for i, d := range devices {
		if seen[d.ID()] {
			t.Errorf("duplicate device id %q", d.ID())
		}
		seen[d.ID()] = true

		want := []string{"sensor-001", "sensor-002", "sensor-003"}[i]
		if d.ID() != want {
			t.Errorf("devices[%d].ID() = %q, want %q", i, d.ID(), want)
		}

		loc := d.Location()
		if loc.Latitude < cfg.Bounds.LatMin || loc.Latitude > cfg.Bounds.LatMax {
			t.Errorf("latitude %v outside bounds", loc.Latitude)
		}
		if loc.Longitude < cfg.Bounds.LonMin || loc.Longitude > cfg.Bounds.LonMax {
			t.Errorf("longitude %v outside bounds", loc.Longitude)
		}
	}
}

func TestLocationStaysConstantAcrossReadings(t *testing.T) {
	d := NewFleet(testConfig(), 7)[0]
	want := d.Location()

	for i := 0; i < 100; i++ {
		got := d.Reading(time.Now()).Location
		if got != want {
			t.Fatalf("reading %d location = %+v, want %+v", i, got, want)
		}
	}
}

func TestReadingsStayInRangeAndDriftSmoothly(t *testing.T) {
	cfg := testConfig()
	d := NewFleet(cfg, 99)[0]

	prev := d.Reading(time.Now())
	for i := 0; i < 5000; i++ {
		got := d.Reading(time.Now())

		if got.TemperatureC < cfg.Sensor.TempMin || got.TemperatureC > cfg.Sensor.TempMax {
			t.Fatalf("temperature %v outside [%v, %v]", got.TemperatureC, cfg.Sensor.TempMin, cfg.Sensor.TempMax)
		}
		if got.HumidityPct < cfg.Sensor.HumidityMin || got.HumidityPct > cfg.Sensor.HumidityMax {
			t.Fatalf("humidity %v outside [%v, %v]", got.HumidityPct, cfg.Sensor.HumidityMin, cfg.Sensor.HumidityMax)
		}

		// One step may never exceed the configured drift (plus rounding slack).
		if delta := math.Abs(got.TemperatureC - prev.TemperatureC); delta > cfg.Sensor.TempDrift+0.1 {
			t.Fatalf("temperature jumped by %v", delta)
		}
		if delta := math.Abs(got.HumidityPct - prev.HumidityPct); delta > cfg.Sensor.HumidityDrift+0.1 {
			t.Fatalf("humidity jumped by %v", delta)
		}

		prev = got
	}
}

func TestSameSeedProducesSameFleet(t *testing.T) {
	a := NewFleet(testConfig(), 1234)[0].Reading(time.Unix(0, 0))
	b := NewFleet(testConfig(), 1234)[0].Reading(time.Unix(0, 0))

	if a != b {
		t.Errorf("readings differ for identical seed: %+v vs %+v", a, b)
	}
}

func TestReadingMarshalsToAssessmentSchema(t *testing.T) {
	d := New("sensor-001", locationFixture(), testConfig().Sensor, rand.New(rand.NewSource(1)))

	payload, err := json.Marshal(d.Reading(time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	for _, key := range []string{"device_id", "timestamp", "temperature_c", "humidity_pct", "location"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("payload missing %q: %s", key, payload)
		}
	}
	if decoded["timestamp"] != "2026-12-01T09:15:00Z" {
		t.Errorf("timestamp = %v, want RFC3339 UTC", decoded["timestamp"])
	}

	location, ok := decoded["location"].(map[string]any)
	if !ok {
		t.Fatalf("location is not an object: %v", decoded["location"])
	}
	if _, ok := location["latitude"]; !ok {
		t.Error("location missing latitude")
	}
	if _, ok := location["longitude"]; !ok {
		t.Error("location missing longitude")
	}
}

func locationFixture() telemetry.Location {
	return telemetry.Location{Latitude: 12.9716, Longitude: 77.5946}
}

package device

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/manan1979/iot-telemetry-platform/simulator/internal/config"
	"github.com/manan1979/iot-telemetry-platform/simulator/internal/telemetry"
)

// Device owns the mutable sensor state of one simulated unit. It is not safe for
// concurrent use: exactly one goroutine drives one Device.
type Device struct {
	id       string
	location telemetry.Location
	model    config.SensorModel
	rng      *rand.Rand

	temperature float64
	humidity    float64
}

func New(id string, location telemetry.Location, model config.SensorModel, rng *rand.Rand) *Device {
	return &Device{
		id:          id,
		location:    location,
		model:       model,
		rng:         rng,
		temperature: midpointJitter(rng, model.TempMin, model.TempMax),
		humidity:    midpointJitter(rng, model.HumidityMin, model.HumidityMax),
	}
}

// NewFleet places count devices at fixed random coordinates inside bounds. The
// coordinates are chosen once here and never change for the device's lifetime.
func NewFleet(cfg config.Config, seed int64) []*Device {
	placement := rand.New(rand.NewSource(seed))
	devices := make([]*Device, 0, cfg.DeviceCount)

	for i := 1; i <= cfg.DeviceCount; i++ {
		location := telemetry.Location{
			Latitude:  telemetry.Round(randInRange(placement, cfg.Bounds.LatMin, cfg.Bounds.LatMax), 6),
			Longitude: telemetry.Round(randInRange(placement, cfg.Bounds.LonMin, cfg.Bounds.LonMax), 6),
		}
		id := fmt.Sprintf("%s-%03d", cfg.DevicePrefix, i)
		devices = append(devices, New(id, location, cfg.Sensor, rand.New(rand.NewSource(seed+int64(i)))))
	}

	return devices
}

func (d *Device) ID() string { return d.id }

func (d *Device) Location() telemetry.Location { return d.location }

// Reading advances the sensor state by one bounded random-walk step and returns
// the telemetry to publish.
func (d *Device) Reading(now time.Time) telemetry.Reading {
	d.temperature = walk(d.rng, d.temperature, d.model.TempDrift, d.model.TempMin, d.model.TempMax)
	d.humidity = walk(d.rng, d.humidity, d.model.HumidityDrift, d.model.HumidityMin, d.model.HumidityMax)

	return telemetry.Reading{
		DeviceID:     d.id,
		Timestamp:    now.UTC().Truncate(time.Second),
		TemperatureC: telemetry.Round(d.temperature, 1),
		HumidityPct:  telemetry.Round(d.humidity, 1),
		Location:     d.location,
	}
}

// walk applies a bounded random step and reflects off the range limits, which
// keeps successive values smooth instead of clipping flat at a boundary.
func walk(rng *rand.Rand, current, drift, min, max float64) float64 {
	next := current + (rng.Float64()*2-1)*drift

	for next < min || next > max {
		if next < min {
			next = min + (min - next)
		}
		if next > max {
			next = max - (next - max)
		}
	}

	return next
}

func midpointJitter(rng *rand.Rand, min, max float64) float64 {
	mid := (min + max) / 2
	spread := (max - min) / 6
	return clamp(mid+(rng.Float64()*2-1)*spread, min, max)
}

func randInRange(rng *rand.Rand, min, max float64) float64 {
	if max <= min {
		return min
	}
	return min + rng.Float64()*(max-min)
}

func clamp(v, min, max float64) float64 {
	switch {
	case v < min:
		return min
	case v > max:
		return max
	default:
		return v
	}
}

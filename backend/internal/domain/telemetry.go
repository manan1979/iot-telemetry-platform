package domain

import (
	"time"
)

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Telemetry is one validated sensor reading.
type Telemetry struct {
	DeviceID     string    `json:"device_id"`
	Timestamp    time.Time `json:"timestamp"`
	TemperatureC float64   `json:"temperature_c"`
	HumidityPct  float64   `json:"humidity_pct"`
	Location     Location  `json:"location"`
	ReceivedAt   time.Time `json:"received_at,omitzero"`
}

// Device is the current known state of a device, derived from its telemetry.
type Device struct {
	DeviceID        string     `json:"device_id"`
	Location        Location   `json:"location"`
	LastTemperature *float64   `json:"last_temperature_c"`
	LastHumidity    *float64   `json:"last_humidity_pct"`
	LastSeenAt      *time.Time `json:"last_seen_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

type DeviceStatus string

const (
	StatusOnline  DeviceStatus = "online"
	StatusOffline DeviceStatus = "offline"
)

// Status reports whether the device has reported within the threshold window.
// Devices that have never reported, or whose last reading predates the window,
// are offline.
func (d Device) Status(now time.Time, threshold time.Duration) DeviceStatus {
	if d.LastSeenAt == nil {
		return StatusOffline
	}
	if now.Sub(*d.LastSeenAt) > threshold {
		return StatusOffline
	}
	return StatusOnline
}

type DeviceView struct {
	Device
	Status DeviceStatus `json:"status"`
}

func (d Device) View(now time.Time, threshold time.Duration) DeviceView {
	return DeviceView{Device: d, Status: d.Status(now, threshold)}
}

type FleetSummary struct {
	TotalDevices       int      `json:"total_devices"`
	OnlineDevices      int      `json:"online_devices"`
	OfflineDevices     int      `json:"offline_devices"`
	AverageTemperature *float64 `json:"average_temperature_c"`
	AverageHumidity    *float64 `json:"average_humidity_pct"`
}

// SummarizeFleet aggregates dashboard counters from the online devices only, so
// stale readings from offline devices do not skew the averages.
func SummarizeFleet(devices []DeviceView) FleetSummary {
	summary := FleetSummary{TotalDevices: len(devices)}

	var tempSum, humiditySum float64
	var tempCount, humidityCount int

	for _, d := range devices {
		if d.Status == StatusOnline {
			summary.OnlineDevices++
		} else {
			summary.OfflineDevices++
			continue
		}
		if d.LastTemperature != nil {
			tempSum += *d.LastTemperature
			tempCount++
		}
		if d.LastHumidity != nil {
			humiditySum += *d.LastHumidity
			humidityCount++
		}
	}

	if tempCount > 0 {
		avg := round(tempSum/float64(tempCount), 1)
		summary.AverageTemperature = &avg
	}
	if humidityCount > 0 {
		avg := round(humiditySum/float64(humidityCount), 1)
		summary.AverageHumidity = &avg
	}

	return summary
}

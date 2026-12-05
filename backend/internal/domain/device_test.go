package domain

import (
	"testing"
	"time"
)

func deviceWithLastSeen(lastSeen *time.Time, temp, humidity float64) Device {
	return Device{
		DeviceID:        "sensor-001",
		LastSeenAt:      lastSeen,
		LastTemperature: &temp,
		LastHumidity:    &humidity,
	}
}

func TestDeviceStatus(t *testing.T) {
	now := fixedNow
	threshold := 20 * time.Second

	recent := now.Add(-5 * time.Second)
	borderline := now.Add(-threshold)
	stale := now.Add(-threshold - time.Millisecond)
	future := now.Add(time.Second)

	tests := map[string]struct {
		lastSeen *time.Time
		want     DeviceStatus
	}{
		"never reported":        {nil, StatusOffline},
		"inside window":         {&recent, StatusOnline},
		"exactly at threshold":  {&borderline, StatusOnline},
		"just outside window":   {&stale, StatusOffline},
		"slightly ahead of now": {&future, StatusOnline},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			device := Device{LastSeenAt: tt.lastSeen}
			if got := device.Status(now, threshold); got != tt.want {
				t.Errorf("Status() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSummarizeFleetAveragesOnlineDevicesOnly(t *testing.T) {
	now := fixedNow
	threshold := 20 * time.Second
	recent := now.Add(-time.Second)
	stale := now.Add(-time.Hour)

	devices := []DeviceView{
		deviceWithLastSeen(&recent, 20, 50).View(now, threshold),
		deviceWithLastSeen(&recent, 30, 60).View(now, threshold),
		deviceWithLastSeen(&stale, 100, 100).View(now, threshold),
		Device{DeviceID: "sensor-004"}.View(now, threshold),
	}

	got := SummarizeFleet(devices)

	if got.TotalDevices != 4 {
		t.Errorf("TotalDevices = %d, want 4", got.TotalDevices)
	}
	if got.OnlineDevices != 2 {
		t.Errorf("OnlineDevices = %d, want 2", got.OnlineDevices)
	}
	if got.OfflineDevices != 2 {
		t.Errorf("OfflineDevices = %d, want 2", got.OfflineDevices)
	}
	if got.AverageTemperature == nil || *got.AverageTemperature != 25 {
		t.Errorf("AverageTemperature = %v, want 25", got.AverageTemperature)
	}
	if got.AverageHumidity == nil || *got.AverageHumidity != 55 {
		t.Errorf("AverageHumidity = %v, want 55", got.AverageHumidity)
	}
}

func TestSummarizeFleetWithNoOnlineDevicesHasNilAverages(t *testing.T) {
	got := SummarizeFleet([]DeviceView{Device{DeviceID: "sensor-001"}.View(fixedNow, time.Minute)})

	if got.AverageTemperature != nil || got.AverageHumidity != nil {
		t.Errorf("averages = %v/%v, want nil", got.AverageTemperature, got.AverageHumidity)
	}
	if got.OnlineDevices != 0 || got.OfflineDevices != 1 {
		t.Errorf("counts = %d online / %d offline", got.OnlineDevices, got.OfflineDevices)
	}
}

func TestSummarizeEmptyFleet(t *testing.T) {
	got := SummarizeFleet(nil)

	if got != (FleetSummary{}) {
		t.Errorf("SummarizeFleet(nil) = %+v, want zero value", got)
	}
}

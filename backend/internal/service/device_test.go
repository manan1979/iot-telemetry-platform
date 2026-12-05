package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/repository"
)

type stubDeviceReader struct {
	devices []domain.Device
	err     error
}

func (s stubDeviceReader) List(context.Context) ([]domain.Device, error) {
	return s.devices, s.err
}

func (s stubDeviceReader) Get(_ context.Context, deviceID string) (domain.Device, error) {
	if s.err != nil {
		return domain.Device{}, s.err
	}
	for _, d := range s.devices {
		if d.DeviceID == deviceID {
			return d, nil
		}
	}
	return domain.Device{}, domain.ErrDeviceNotFound
}

type stubTelemetryReader struct {
	lastQuery repository.HistoryQuery
	page      repository.HistoryPage
	latest    domain.Telemetry
	err       error
}

func (s *stubTelemetryReader) History(_ context.Context, q repository.HistoryQuery) (repository.HistoryPage, error) {
	s.lastQuery = q
	return s.page, s.err
}

func (s *stubTelemetryReader) LatestForDevice(context.Context, string) (domain.Telemetry, error) {
	return s.latest, s.err
}

func (s *stubTelemetryReader) LatestForAllDevices(context.Context) ([]domain.Telemetry, error) {
	return []domain.Telemetry{s.latest}, s.err
}

func testLimits() Limits {
	return Limits{
		OnlineThreshold: 20 * time.Second,
		DefaultWindow:   time.Hour,
		MaxWindow:       24 * time.Hour,
		DefaultLimit:    1000,
		MaxLimit:        5000,
	}
}

func newDevices(reader DeviceReader, telemetry TelemetryReader) *Devices {
	s := NewDevices(reader, telemetry, testLimits())
	s.now = func() time.Time { return now }
	return s
}

func deviceFixture(id string, lastSeen time.Time, temp, humidity float64) domain.Device {
	return domain.Device{
		DeviceID:        id,
		Location:        domain.Location{Latitude: 12.97, Longitude: 77.59},
		LastTemperature: &temp,
		LastHumidity:    &humidity,
		LastSeenAt:      &lastSeen,
	}
}

func TestFleetAnnotatesStatusAndSummary(t *testing.T) {
	reader := stubDeviceReader{devices: []domain.Device{
		deviceFixture("sensor-001", now.Add(-2*time.Second), 20, 40),
		deviceFixture("sensor-002", now.Add(-10*time.Minute), 30, 60),
	}}

	fleet, err := newDevices(reader, &stubTelemetryReader{}).Fleet(context.Background())
	if err != nil {
		t.Fatalf("Fleet() error = %v", err)
	}

	if fleet.Devices[0].Status != domain.StatusOnline {
		t.Errorf("sensor-001 status = %q, want online", fleet.Devices[0].Status)
	}
	if fleet.Devices[1].Status != domain.StatusOffline {
		t.Errorf("sensor-002 status = %q, want offline", fleet.Devices[1].Status)
	}
	if fleet.Summary.OnlineDevices != 1 || fleet.Summary.TotalDevices != 2 {
		t.Errorf("summary = %+v", fleet.Summary)
	}
	if fleet.Summary.AverageTemperature == nil || *fleet.Summary.AverageTemperature != 20 {
		t.Errorf("AverageTemperature = %v, want 20 (online devices only)", fleet.Summary.AverageTemperature)
	}
}

func TestFleetWithNoDevicesReturnsEmptySlice(t *testing.T) {
	fleet, err := newDevices(stubDeviceReader{}, &stubTelemetryReader{}).Fleet(context.Background())
	if err != nil {
		t.Fatalf("Fleet() error = %v", err)
	}
	if fleet.Devices == nil {
		t.Error("Devices = nil, want empty slice so the API emits [] not null")
	}
	if fleet.Summary.TotalDevices != 0 {
		t.Errorf("TotalDevices = %d, want 0", fleet.Summary.TotalDevices)
	}
}

func TestHistoryDefaultsToRollingHourWindow(t *testing.T) {
	reader := stubDeviceReader{devices: []domain.Device{deviceFixture("sensor-001", now, 20, 40)}}
	telemetry := &stubTelemetryReader{}

	history, err := newDevices(reader, telemetry).History(context.Background(), HistoryRequest{DeviceID: "sensor-001"})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}

	if !history.From.Equal(now.Add(-time.Hour)) || !history.To.Equal(now) {
		t.Errorf("window = %s..%s, want the trailing hour", history.From, history.To)
	}
	if telemetry.lastQuery.Limit != testLimits().DefaultLimit {
		t.Errorf("limit = %d, want default %d", telemetry.lastQuery.Limit, testLimits().DefaultLimit)
	}
	if telemetry.lastQuery.DeviceID != "sensor-001" {
		t.Errorf("DeviceID = %q", telemetry.lastQuery.DeviceID)
	}
}

func TestHistoryDerivesFromWhenOnlyToIsGiven(t *testing.T) {
	reader := stubDeviceReader{devices: []domain.Device{deviceFixture("sensor-001", now, 20, 40)}}
	to := now.Add(-30 * time.Minute)

	history, err := newDevices(reader, &stubTelemetryReader{}).History(context.Background(), HistoryRequest{DeviceID: "sensor-001", To: &to})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}

	if !history.From.Equal(to.Add(-time.Hour)) {
		t.Errorf("From = %s, want %s", history.From, to.Add(-time.Hour))
	}
}

func TestHistoryRejectsInvalidRanges(t *testing.T) {
	reader := stubDeviceReader{devices: []domain.Device{deviceFixture("sensor-001", now, 20, 40)}}
	service := newDevices(reader, &stubTelemetryReader{})

	inverted := HistoryRequest{DeviceID: "sensor-001"}
	from, to := now, now.Add(-time.Hour)
	inverted.From, inverted.To = &from, &to

	tooWide := HistoryRequest{DeviceID: "sensor-001"}
	wideFrom := now.Add(-48 * time.Hour)
	tooWide.From, tooWide.To = &wideFrom, &now

	zeroLimit := 0
	hugeLimit := 10_000
	negativeOffset := -1

	tests := map[string]HistoryRequest{
		"inverted range":  inverted,
		"range too wide":  tooWide,
		"zero limit":      {DeviceID: "sensor-001", Limit: &zeroLimit},
		"limit too large": {DeviceID: "sensor-001", Limit: &hugeLimit},
		"negative offset": {DeviceID: "sensor-001", Offset: &negativeOffset},
	}

	for name, req := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := service.History(context.Background(), req); !errors.Is(err, domain.ErrInvalidRange) {
				t.Fatalf("error = %v, want ErrInvalidRange", err)
			}
		})
	}
}

func TestHistoryForUnknownDeviceReturnsNotFound(t *testing.T) {
	_, err := newDevices(stubDeviceReader{}, &stubTelemetryReader{}).History(context.Background(), HistoryRequest{DeviceID: "ghost-001"})

	if !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Fatalf("error = %v, want ErrDeviceNotFound", err)
	}
}

func TestGetUnknownDeviceReturnsNotFound(t *testing.T) {
	_, err := newDevices(stubDeviceReader{}, &stubTelemetryReader{}).Get(context.Background(), "ghost-001")

	if !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Fatalf("error = %v, want ErrDeviceNotFound", err)
	}
}

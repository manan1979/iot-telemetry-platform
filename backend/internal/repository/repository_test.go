package repository_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	backend "github.com/manan1979/iot-telemetry-platform/backend"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/database"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/repository"
)

var pool *pgxpool.Pool

// TestMain runs the repository suite against a real PostgreSQL instance. Set
// TEST_DATABASE_URL to enable it; without it the suite is skipped so unit tests
// stay runnable with no infrastructure.
func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		os.Exit(m.Run())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	connected, err := database.Connect(ctx, database.PoolConfig{
		URL:            url,
		MaxConns:       5,
		MinConns:       1,
		ConnectTimeout: 15 * time.Second,
	})
	if err != nil {
		slog.Error("repository tests require a reachable TEST_DATABASE_URL", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := database.Migrate(ctx, connected, backend.Migrations, logger); err != nil {
		slog.Error("migrate test database", "error", err)
		os.Exit(1)
	}

	pool = connected
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func setup(t *testing.T) (*repository.DeviceRepository, *repository.TelemetryRepository) {
	t.Helper()

	if pool == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	if _, err := pool.Exec(context.Background(), "TRUNCATE telemetry, devices RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	return repository.NewDeviceRepository(pool), repository.NewTelemetryRepository(pool)
}

func reading(deviceID string, ts time.Time, temp, humidity float64) domain.Telemetry {
	return domain.Telemetry{
		DeviceID:     deviceID,
		Timestamp:    ts.UTC(),
		TemperatureC: temp,
		HumidityPct:  humidity,
		Location:     domain.Location{Latitude: 12.9716, Longitude: 77.5946},
		ReceivedAt:   time.Now().UTC(),
	}
}

func TestInsertCreatesDeviceAndTelemetry(t *testing.T) {
	devices, telemetry := setup(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Second)

	if err := telemetry.Insert(ctx, reading("sensor-001", at, 24.6, 58.2)); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}

	device, err := devices.Get(ctx, "sensor-001")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if device.LastTemperature == nil || *device.LastTemperature != 24.6 {
		t.Errorf("LastTemperature = %v, want 24.6", device.LastTemperature)
	}
	if device.LastSeenAt == nil || !device.LastSeenAt.Equal(at) {
		t.Errorf("LastSeenAt = %v, want %v", device.LastSeenAt, at)
	}
	if device.Location.Latitude != 12.9716 {
		t.Errorf("Location = %+v", device.Location)
	}

	latest, err := telemetry.LatestForDevice(ctx, "sensor-001")
	if err != nil {
		t.Fatalf("LatestForDevice() error = %v", err)
	}
	if !latest.Timestamp.Equal(at) || latest.HumidityPct != 58.2 {
		t.Errorf("latest = %+v", latest)
	}
}

func TestInsertRejectsDuplicateReading(t *testing.T) {
	_, telemetry := setup(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Second)

	first := reading("sensor-001", at, 24.6, 58.2)
	if err := telemetry.Insert(ctx, first); err != nil {
		t.Fatalf("first Insert() error = %v", err)
	}

	err := telemetry.Insert(ctx, first)
	if !errors.Is(err, domain.ErrDuplicateRecord) {
		t.Fatalf("second Insert() error = %v, want ErrDuplicateRecord", err)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM telemetry").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("stored %d rows, want 1", count)
	}
}

func TestInsertDoesNotRegressDeviceStateOnOutOfOrderReading(t *testing.T) {
	devices, telemetry := setup(t)
	ctx := context.Background()
	newest := time.Now().UTC().Truncate(time.Second)
	older := newest.Add(-30 * time.Second)

	if err := telemetry.Insert(ctx, reading("sensor-001", newest, 30, 70)); err != nil {
		t.Fatalf("Insert(newest) error = %v", err)
	}
	if err := telemetry.Insert(ctx, reading("sensor-001", older, 10, 20)); err != nil {
		t.Fatalf("Insert(older) error = %v", err)
	}

	device, err := devices.Get(ctx, "sensor-001")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if *device.LastTemperature != 30 || !device.LastSeenAt.Equal(newest) {
		t.Errorf("device regressed to the older reading: %+v", device)
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM telemetry WHERE device_id = 'sensor-001'").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 2 {
		t.Errorf("stored %d rows, want both readings kept", count)
	}
}

func TestHistoryReturnsNewestWindowSortedAscending(t *testing.T) {
	_, telemetry := setup(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 10; i++ {
		at := base.Add(-time.Duration(i) * time.Minute)
		if err := telemetry.Insert(ctx, reading("sensor-001", at, float64(20+i), 50)); err != nil {
			t.Fatalf("Insert() error = %v", err)
		}
	}

	page, err := telemetry.History(ctx, repository.HistoryQuery{
		DeviceID: "sensor-001",
		From:     base.Add(-time.Hour),
		To:       base,
		Limit:    4,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}

	if len(page.Readings) != 4 {
		t.Fatalf("got %d readings, want 4", len(page.Readings))
	}
	if !page.HasMore {
		t.Error("HasMore = false, want true")
	}
	for i := 1; i < len(page.Readings); i++ {
		if !page.Readings[i-1].Timestamp.Before(page.Readings[i].Timestamp) {
			t.Fatalf("readings are not ascending: %v then %v", page.Readings[i-1].Timestamp, page.Readings[i].Timestamp)
		}
	}
	// A LIMIT must keep the newest readings, not the oldest ones.
	if !page.Readings[len(page.Readings)-1].Timestamp.Equal(base) {
		t.Errorf("last reading = %v, want the newest %v", page.Readings[len(page.Readings)-1].Timestamp, base)
	}
}

func TestHistoryRespectsWindowAndOffset(t *testing.T) {
	_, telemetry := setup(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 5; i++ {
		if err := telemetry.Insert(ctx, reading("sensor-001", base.Add(-time.Duration(i)*time.Hour), 20, 50)); err != nil {
			t.Fatalf("Insert() error = %v", err)
		}
	}

	page, err := telemetry.History(ctx, repository.HistoryQuery{
		DeviceID: "sensor-001",
		From:     base.Add(-90 * time.Minute),
		To:       base,
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}
	if len(page.Readings) != 2 {
		t.Errorf("window returned %d readings, want 2", len(page.Readings))
	}

	offsetPage, err := telemetry.History(ctx, repository.HistoryQuery{
		DeviceID: "sensor-001",
		From:     base.Add(-24 * time.Hour),
		To:       base,
		Limit:    2,
		Offset:   2,
	})
	if err != nil {
		t.Fatalf("History(offset) error = %v", err)
	}
	if len(offsetPage.Readings) != 2 {
		t.Fatalf("offset page returned %d readings, want 2", len(offsetPage.Readings))
	}
	if !offsetPage.Readings[1].Timestamp.Equal(base.Add(-2 * time.Hour)) {
		t.Errorf("offset page newest = %v, want %v", offsetPage.Readings[1].Timestamp, base.Add(-2*time.Hour))
	}
}

func TestHistoryForDeviceWithoutTelemetryIsEmpty(t *testing.T) {
	_, telemetry := setup(t)
	ctx := context.Background()

	page, err := telemetry.History(ctx, repository.HistoryQuery{
		DeviceID: "sensor-404",
		From:     time.Now().Add(-time.Hour),
		To:       time.Now(),
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("History() error = %v", err)
	}
	if len(page.Readings) != 0 || page.HasMore {
		t.Errorf("page = %+v, want empty", page)
	}
}

func TestLatestForAllDevicesReturnsOneRowPerDevice(t *testing.T) {
	_, telemetry := setup(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Second)

	for _, deviceID := range []string{"sensor-001", "sensor-002", "sensor-003"} {
		for i := 0; i < 3; i++ {
			if err := telemetry.Insert(ctx, reading(deviceID, base.Add(-time.Duration(i)*time.Minute), float64(20+i), 50)); err != nil {
				t.Fatalf("Insert() error = %v", err)
			}
		}
	}

	latest, err := telemetry.LatestForAllDevices(ctx)
	if err != nil {
		t.Fatalf("LatestForAllDevices() error = %v", err)
	}
	if len(latest) != 3 {
		t.Fatalf("got %d readings, want 3", len(latest))
	}
	for _, reading := range latest {
		if !reading.Timestamp.Equal(base) {
			t.Errorf("%s latest = %v, want %v", reading.DeviceID, reading.Timestamp, base)
		}
	}
}

func TestGetAndLatestReportMissingDevice(t *testing.T) {
	devices, telemetry := setup(t)
	ctx := context.Background()

	if _, err := devices.Get(ctx, "ghost-001"); !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Errorf("Get() error = %v, want ErrDeviceNotFound", err)
	}
	if _, err := telemetry.LatestForDevice(ctx, "ghost-001"); !errors.Is(err, domain.ErrDeviceNotFound) {
		t.Errorf("LatestForDevice() error = %v, want ErrDeviceNotFound", err)
	}
}

func TestListReturnsDevicesOrderedByID(t *testing.T) {
	devices, telemetry := setup(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Second)

	for _, deviceID := range []string{"sensor-003", "sensor-001", "sensor-002"} {
		if err := telemetry.Insert(ctx, reading(deviceID, at, 24, 50)); err != nil {
			t.Fatalf("Insert() error = %v", err)
		}
	}

	list, err := devices.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("got %d devices, want 3", len(list))
	}
	for i, want := range []string{"sensor-001", "sensor-002", "sensor-003"} {
		if list[i].DeviceID != want {
			t.Errorf("list[%d] = %q, want %q", i, list[i].DeviceID, want)
		}
	}
}

func TestConcurrentInsertsStayConsistent(t *testing.T) {
	devices, telemetry := setup(t)
	ctx := context.Background()
	base := time.Now().UTC().Truncate(time.Second)

	const workers, perWorker = 4, 25
	errs := make(chan error, workers*perWorker)

	for w := 0; w < workers; w++ {
		go func(w int) {
			for i := 0; i < perWorker; i++ {
				at := base.Add(-time.Duration(w*perWorker+i) * time.Second)
				errs <- telemetry.Insert(ctx, reading("sensor-001", at, 24, 50))
			}
		}(w)
	}

	for i := 0; i < workers*perWorker; i++ {
		if err := <-errs; err != nil && !errors.Is(err, domain.ErrDuplicateRecord) {
			t.Fatalf("Insert() error = %v", err)
		}
	}

	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM telemetry").Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != workers*perWorker {
		t.Errorf("stored %d rows, want %d", count, workers*perWorker)
	}

	device, err := devices.Get(ctx, "sensor-001")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if !device.LastSeenAt.Equal(base) {
		t.Errorf("LastSeenAt = %v, want the newest reading %v", device.LastSeenAt, base)
	}
}

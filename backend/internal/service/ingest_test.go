package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

const namespace = "test-ns"

var now = time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type stubWriter struct {
	mu       sync.Mutex
	inserted []domain.Telemetry
	err      error
	seen     map[string]bool
}

func newStubWriter(err error) *stubWriter {
	return &stubWriter{err: err, seen: make(map[string]bool)}
}

func (s *stubWriter) Insert(_ context.Context, t domain.Telemetry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.err != nil {
		return s.err
	}

	key := t.DeviceID + t.Timestamp.String()
	if s.seen[key] {
		return fmt.Errorf("%w: %s", domain.ErrDuplicateRecord, t.DeviceID)
	}
	s.seen[key] = true
	s.inserted = append(s.inserted, t)
	return nil
}

func (s *stubWriter) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.inserted)
}

type stubBroadcaster struct {
	mu        sync.Mutex
	published []domain.Telemetry
}

func (s *stubBroadcaster) PublishTelemetry(t domain.Telemetry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.published = append(s.published, t)
}

func (s *stubBroadcaster) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.published)
}

func newIngest(writer TelemetryWriter, broadcaster TelemetryBroadcaster) *Ingest {
	validator := domain.NewValidator()
	validator.Now = func() time.Time { return now }
	return NewIngest(namespace, validator, writer, broadcaster, time.Second, discardLogger())
}

func topic(deviceID string) string {
	return domain.TelemetryTopic(namespace, deviceID)
}

func payload(deviceID, timestamp string, temperature, humidity float64) []byte {
	return []byte(fmt.Sprintf(
		`{"device_id":%q,"timestamp":%q,"temperature_c":%v,"humidity_pct":%v,"location":{"latitude":12.97,"longitude":77.59}}`,
		deviceID, timestamp, temperature, humidity,
	))
}

func TestIngestPersistsAndBroadcastsValidTelemetry(t *testing.T) {
	writer, broadcaster := newStubWriter(nil), &stubBroadcaster{}

	newIngest(writer, broadcaster).Handle(context.Background(), topic("sensor-001"), payload("sensor-001", "2026-12-01T09:15:00Z", 24.6, 58.2))

	if writer.count() != 1 {
		t.Fatalf("inserted %d readings, want 1", writer.count())
	}
	if broadcaster.count() != 1 {
		t.Fatalf("broadcast %d events, want 1", broadcaster.count())
	}
	if got := writer.inserted[0]; got.DeviceID != "sensor-001" || got.TemperatureC != 24.6 {
		t.Errorf("stored reading = %+v", got)
	}
}

func TestIngestDropsInvalidTelemetryWithoutPersistingOrBroadcasting(t *testing.T) {
	tests := map[string]struct {
		topic   string
		payload []byte
	}{
		"malformed json": {
			topic("sensor-001"), []byte(`{"device_id":`),
		},
		"topic payload mismatch": {
			topic("sensor-002"), payload("sensor-001", "2026-12-01T09:15:00Z", 24, 50),
		},
		"temperature out of range": {
			topic("sensor-001"), payload("sensor-001", "2026-12-01T09:15:00Z", 500, 50),
		},
		"humidity out of range": {
			topic("sensor-001"), payload("sensor-001", "2026-12-01T09:15:00Z", 24, 150),
		},
		"invalid gps": {
			topic("sensor-001"), []byte(`{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":24,"humidity_pct":50,"location":{"latitude":1200,"longitude":77}}`),
		},
		"foreign namespace": {
			domain.TelemetryTopic("someone-else", "sensor-001"), payload("sensor-001", "2026-12-01T09:15:00Z", 24, 50),
		},
		"unexpected topic shape": {
			"iot-assessment/" + namespace + "/devices/sensor-001", payload("sensor-001", "2026-12-01T09:15:00Z", 24, 50),
		},
		"stale timestamp": {
			topic("sensor-001"), payload("sensor-001", "2020-01-01T00:00:00Z", 24, 50),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			writer, broadcaster := newStubWriter(nil), &stubBroadcaster{}

			ingest := newIngest(writer, broadcaster)
			ingest.Handle(context.Background(), tt.topic, tt.payload)

			if writer.count() != 0 {
				t.Errorf("persisted %d readings, want 0", writer.count())
			}
			if broadcaster.count() != 0 {
				t.Errorf("broadcast %d events, want 0", broadcaster.count())
			}
			if got := ingest.Stats().Rejected; got != 1 {
				t.Errorf("Stats().Rejected = %d, want 1", got)
			}
		})
	}
}

func TestIngestTreatsRedeliveredMessageAsDuplicate(t *testing.T) {
	writer, broadcaster := newStubWriter(nil), &stubBroadcaster{}
	ingest := newIngest(writer, broadcaster)
	message := payload("sensor-001", "2026-12-01T09:15:00Z", 24.6, 58.2)

	ingest.Handle(context.Background(), topic("sensor-001"), message)
	ingest.Handle(context.Background(), topic("sensor-001"), message)

	if writer.count() != 1 {
		t.Errorf("stored %d readings, want 1", writer.count())
	}
	if broadcaster.count() != 1 {
		t.Errorf("broadcast %d events, want 1 (duplicates must not re-broadcast)", broadcaster.count())
	}

	stats := ingest.Stats()
	if stats.Accepted != 1 || stats.Duplicates != 1 {
		t.Errorf("stats = %+v, want 1 accepted / 1 duplicate", stats)
	}
}

func TestIngestDoesNotBroadcastWhenPersistenceFails(t *testing.T) {
	writer, broadcaster := newStubWriter(errors.New("connection refused")), &stubBroadcaster{}
	ingest := newIngest(writer, broadcaster)

	ingest.Handle(context.Background(), topic("sensor-001"), payload("sensor-001", "2026-12-01T09:15:00Z", 24, 50))

	if broadcaster.count() != 0 {
		t.Errorf("broadcast %d events, want 0", broadcaster.count())
	}
	if got := ingest.Stats().Failed; got != 1 {
		t.Errorf("Stats().Failed = %d, want 1", got)
	}
}

func TestIngestIsSafeUnderConcurrentMessages(t *testing.T) {
	writer, broadcaster := newStubWriter(nil), &stubBroadcaster{}
	ingest := newIngest(writer, broadcaster)

	const devices, readings = 5, 20
	var wg sync.WaitGroup

	for d := 1; d <= devices; d++ {
		for r := 0; r < readings; r++ {
			wg.Add(1)
			go func(d, r int) {
				defer wg.Done()
				deviceID := fmt.Sprintf("sensor-%03d", d)
				timestamp := now.Add(-time.Duration(r) * time.Second).Format(time.RFC3339)
				ingest.Handle(context.Background(), topic(deviceID), payload(deviceID, timestamp, 24, 50))
			}(d, r)
		}
	}
	wg.Wait()

	if got := ingest.Stats().Accepted; got != devices*readings {
		t.Errorf("Stats().Accepted = %d, want %d", got, devices*readings)
	}
	if writer.count() != devices*readings {
		t.Errorf("stored %d readings, want %d", writer.count(), devices*readings)
	}
}

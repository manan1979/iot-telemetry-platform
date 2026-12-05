package service

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

type TelemetryWriter interface {
	Insert(ctx context.Context, t domain.Telemetry) error
}

type TelemetryBroadcaster interface {
	PublishTelemetry(t domain.Telemetry)
}

type IngestStats struct {
	Accepted   int64 `json:"accepted"`
	Rejected   int64 `json:"rejected"`
	Duplicates int64 `json:"duplicates"`
	Failed     int64 `json:"failed"`
}

// Ingest validates one MQTT message, persists it, and only then publishes it to
// connected dashboards.
type Ingest struct {
	namespace    string
	validator    domain.Validator
	writer       TelemetryWriter
	broadcaster  TelemetryBroadcaster
	writeTimeout time.Duration
	logger       *slog.Logger

	accepted   atomic.Int64
	rejected   atomic.Int64
	duplicates atomic.Int64
	failed     atomic.Int64
}

func NewIngest(namespace string, validator domain.Validator, writer TelemetryWriter, broadcaster TelemetryBroadcaster, writeTimeout time.Duration, logger *slog.Logger) *Ingest {
	return &Ingest{
		namespace:    namespace,
		validator:    validator,
		writer:       writer,
		broadcaster:  broadcaster,
		writeTimeout: writeTimeout,
		logger:       logger,
	}
}

// Handle never returns an error for bad input: a malformed payload is a device
// problem, not an ingestion failure, and must not stop the pipeline.
func (i *Ingest) Handle(ctx context.Context, topic string, payload []byte) {
	deviceID, err := domain.ParseTelemetryTopic(i.namespace, topic)
	if err != nil {
		i.rejected.Add(1)
		i.logger.Warn("rejected telemetry topic", "topic", topic, "error", err)
		return
	}

	reading, err := i.validator.Validate(deviceID, payload)
	if err != nil {
		i.rejected.Add(1)
		i.logger.Warn("rejected telemetry payload", "topic", topic, "device_id", deviceID, "error", err)
		return
	}

	writeCtx, cancel := context.WithTimeout(ctx, i.writeTimeout)
	defer cancel()

	switch err := i.writer.Insert(writeCtx, reading); {
	case err == nil:
		i.accepted.Add(1)
		i.broadcaster.PublishTelemetry(reading)
		i.logger.Debug("telemetry stored", "device_id", reading.DeviceID, "recorded_at", reading.Timestamp)

	case errors.Is(err, domain.ErrDuplicateRecord):
		// Re-delivered message (QoS 1 is at-least-once): already stored, and
		// already broadcast, so it is neither an error nor a new event.
		i.duplicates.Add(1)
		i.logger.Debug("duplicate telemetry ignored", "device_id", reading.DeviceID, "recorded_at", reading.Timestamp)

	default:
		i.failed.Add(1)
		i.logger.Error("persist telemetry", "device_id", reading.DeviceID, "error", err)
	}
}

func (i *Ingest) Stats() IngestStats {
	return IngestStats{
		Accepted:   i.accepted.Load(),
		Rejected:   i.rejected.Load(),
		Duplicates: i.duplicates.Load(),
		Failed:     i.failed.Load(),
	}
}

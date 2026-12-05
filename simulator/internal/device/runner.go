package device

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"
)

type Publisher interface {
	Publish(ctx context.Context, topic string, payload []byte) error
}

type TopicResolver func(deviceID string) string

// Run drives one goroutine per device until ctx is cancelled, then waits for all
// of them to return. Publish errors are logged and retried on the next tick so a
// broker hiccup never stops the fleet.
func Run(ctx context.Context, devices []*Device, pub Publisher, topicFor TopicResolver, interval time.Duration, logger *slog.Logger) {
	var wg sync.WaitGroup

	for _, d := range devices {
		wg.Add(1)
		go func(d *Device) {
			defer wg.Done()
			publishLoop(ctx, d, pub, topicFor(d.ID()), interval, logger.With("device_id", d.ID()))
		}(d)
	}

	wg.Wait()
}

func publishLoop(ctx context.Context, d *Device, pub Publisher, topic string, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logger.Info("device started",
		"topic", topic,
		"latitude", d.Location().Latitude,
		"longitude", d.Location().Longitude,
	)

	publish(ctx, d, pub, topic, logger)

	for {
		select {
		case <-ctx.Done():
			logger.Info("device stopped")
			return
		case <-ticker.C:
			publish(ctx, d, pub, topic, logger)
		}
	}
}

func publish(ctx context.Context, d *Device, pub Publisher, topic string, logger *slog.Logger) {
	reading := d.Reading(time.Now())

	payload, err := json.Marshal(reading)
	if err != nil {
		logger.Error("marshal telemetry", "error", err)
		return
	}

	if err := pub.Publish(ctx, topic, payload); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		logger.Warn("publish failed, will retry on next tick", "error", err)
		return
	}

	logger.Debug("telemetry published",
		"temperature_c", reading.TemperatureC,
		"humidity_pct", reading.HumidityPct,
	)
}

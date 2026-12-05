package service

import (
	"context"
	"fmt"
	"time"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/repository"
)

type DeviceReader interface {
	List(ctx context.Context) ([]domain.Device, error)
	Get(ctx context.Context, deviceID string) (domain.Device, error)
}

type TelemetryReader interface {
	History(ctx context.Context, q repository.HistoryQuery) (repository.HistoryPage, error)
	LatestForDevice(ctx context.Context, deviceID string) (domain.Telemetry, error)
	LatestForAllDevices(ctx context.Context) ([]domain.Telemetry, error)
}

type Limits struct {
	OnlineThreshold time.Duration
	DefaultWindow   time.Duration
	MaxWindow       time.Duration
	DefaultLimit    int
	MaxLimit        int
}

type Devices struct {
	devices   DeviceReader
	telemetry TelemetryReader
	limits    Limits
	now       func() time.Time
}

func NewDevices(devices DeviceReader, telemetry TelemetryReader, limits Limits) *Devices {
	return &Devices{devices: devices, telemetry: telemetry, limits: limits, now: time.Now}
}

type Fleet struct {
	Devices []domain.DeviceView `json:"devices"`
	Summary domain.FleetSummary `json:"summary"`
}

func (s *Devices) Fleet(ctx context.Context) (Fleet, error) {
	devices, err := s.devices.List(ctx)
	if err != nil {
		return Fleet{}, err
	}

	now := s.now().UTC()
	views := make([]domain.DeviceView, 0, len(devices))
	for _, device := range devices {
		views = append(views, device.View(now, s.limits.OnlineThreshold))
	}

	return Fleet{Devices: views, Summary: domain.SummarizeFleet(views)}, nil
}

func (s *Devices) Get(ctx context.Context, deviceID string) (domain.DeviceView, error) {
	device, err := s.devices.Get(ctx, deviceID)
	if err != nil {
		return domain.DeviceView{}, err
	}
	return device.View(s.now().UTC(), s.limits.OnlineThreshold), nil
}

type HistoryRequest struct {
	DeviceID string
	From     *time.Time
	To       *time.Time
	Limit    *int
	Offset   *int
}

type History struct {
	DeviceID string             `json:"device_id"`
	From     time.Time          `json:"from"`
	To       time.Time          `json:"to"`
	Count    int                `json:"count"`
	HasMore  bool               `json:"has_more"`
	Readings []domain.Telemetry `json:"readings"`
}

// History resolves the requested window against the configured defaults and
// guardrails, then loads the page. A request without from/to yields the rolling
// default window, which is the one-hour view the dashboard charts use.
func (s *Devices) History(ctx context.Context, req HistoryRequest) (History, error) {
	if _, err := s.devices.Get(ctx, req.DeviceID); err != nil {
		return History{}, err
	}

	window, err := s.resolveWindow(req.From, req.To)
	if err != nil {
		return History{}, err
	}

	limit := s.limits.DefaultLimit
	if req.Limit != nil {
		if *req.Limit < 1 || *req.Limit > s.limits.MaxLimit {
			return History{}, fmt.Errorf("%w: limit must be between 1 and %d", domain.ErrInvalidRange, s.limits.MaxLimit)
		}
		limit = *req.Limit
	}

	offset := 0
	if req.Offset != nil {
		if *req.Offset < 0 {
			return History{}, fmt.Errorf("%w: offset must not be negative", domain.ErrInvalidRange)
		}
		offset = *req.Offset
	}

	page, err := s.telemetry.History(ctx, repository.HistoryQuery{
		DeviceID: req.DeviceID,
		From:     window.from,
		To:       window.to,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return History{}, err
	}

	return History{
		DeviceID: req.DeviceID,
		From:     window.from,
		To:       window.to,
		Count:    len(page.Readings),
		HasMore:  page.HasMore,
		Readings: page.Readings,
	}, nil
}

func (s *Devices) LatestForDevice(ctx context.Context, deviceID string) (domain.Telemetry, error) {
	if _, err := s.devices.Get(ctx, deviceID); err != nil {
		return domain.Telemetry{}, err
	}
	return s.telemetry.LatestForDevice(ctx, deviceID)
}

func (s *Devices) LatestForAllDevices(ctx context.Context) ([]domain.Telemetry, error) {
	return s.telemetry.LatestForAllDevices(ctx)
}

type window struct {
	from time.Time
	to   time.Time
}

func (s *Devices) resolveWindow(from, to *time.Time) (window, error) {
	now := s.now().UTC()

	resolved := window{to: now, from: now.Add(-s.limits.DefaultWindow)}
	if to != nil {
		resolved.to = to.UTC()
		resolved.from = resolved.to.Add(-s.limits.DefaultWindow)
	}
	if from != nil {
		resolved.from = from.UTC()
	}

	if !resolved.from.Before(resolved.to) {
		return window{}, fmt.Errorf("%w: from must be before to", domain.ErrInvalidRange)
	}
	if span := resolved.to.Sub(resolved.from); span > s.limits.MaxWindow {
		return window{}, fmt.Errorf("%w: range %s exceeds the maximum of %s", domain.ErrInvalidRange, span, s.limits.MaxWindow)
	}

	return resolved, nil
}

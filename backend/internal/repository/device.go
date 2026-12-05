package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

const deviceColumns = `device_id, latitude, longitude, last_temperature_c, last_humidity_pct, last_seen_at, created_at, updated_at`

type DeviceRepository struct {
	pool *pgxpool.Pool
}

func NewDeviceRepository(pool *pgxpool.Pool) *DeviceRepository {
	return &DeviceRepository{pool: pool}
}

// List returns every known device in one query; the dashboard reads device state
// straight from the devices table instead of aggregating telemetry per device.
func (r *DeviceRepository) List(ctx context.Context) ([]domain.Device, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+deviceColumns+` FROM devices ORDER BY device_id`)
	if err != nil {
		return nil, fmt.Errorf("query devices: %w", err)
	}
	defer rows.Close()

	devices := make([]domain.Device, 0, 8)
	for rows.Next() {
		device, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

func (r *DeviceRepository) Get(ctx context.Context, deviceID string) (domain.Device, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+deviceColumns+` FROM devices WHERE device_id = $1`, deviceID)

	device, err := scanDevice(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Device{}, fmt.Errorf("%w: %s", domain.ErrDeviceNotFound, deviceID)
	}
	if err != nil {
		return domain.Device{}, err
	}
	return device, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanDevice(row scanner) (domain.Device, error) {
	var device domain.Device
	err := row.Scan(
		&device.DeviceID,
		&device.Location.Latitude,
		&device.Location.Longitude,
		&device.LastTemperature,
		&device.LastHumidity,
		&device.LastSeenAt,
		&device.CreatedAt,
		&device.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Device{}, err
		}
		return domain.Device{}, fmt.Errorf("scan device: %w", err)
	}
	return device, nil
}

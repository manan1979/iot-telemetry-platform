package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

const telemetryColumns = `device_id, recorded_at, temperature_c, humidity_pct, latitude, longitude, received_at`

type TelemetryRepository struct {
	pool *pgxpool.Pool
}

func NewTelemetryRepository(pool *pgxpool.Pool) *TelemetryRepository {
	return &TelemetryRepository{pool: pool}
}

type HistoryQuery struct {
	DeviceID string
	From     time.Time
	To       time.Time
	Limit    int
	Offset   int
}

type HistoryPage struct {
	Readings []domain.Telemetry
	HasMore  bool
}

// Insert stores one reading and refreshes the device row in a single
// transaction. Returns domain.ErrDuplicateRecord when the (device_id,
// recorded_at) pair was already stored, which makes MQTT redelivery harmless.
func (r *TelemetryRepository) Insert(ctx context.Context, t domain.Telemetry) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin telemetry transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.WithoutCancel(ctx))
	}()

	// Guarded upsert: an out-of-order reading creates the device if needed but
	// never overwrites newer state with older values.
	if _, err := tx.Exec(ctx, `
		INSERT INTO devices (device_id, latitude, longitude, last_temperature_c, last_humidity_pct, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (device_id) DO UPDATE SET
			latitude           = EXCLUDED.latitude,
			longitude          = EXCLUDED.longitude,
			last_temperature_c = EXCLUDED.last_temperature_c,
			last_humidity_pct  = EXCLUDED.last_humidity_pct,
			last_seen_at       = EXCLUDED.last_seen_at,
			updated_at         = now()
		WHERE devices.last_seen_at IS NULL OR devices.last_seen_at < EXCLUDED.last_seen_at`,
		t.DeviceID, t.Location.Latitude, t.Location.Longitude, t.TemperatureC, t.HumidityPct, t.Timestamp,
	); err != nil {
		return fmt.Errorf("upsert device %s: %w", t.DeviceID, err)
	}

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO telemetry (device_id, recorded_at, temperature_c, humidity_pct, latitude, longitude, received_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (device_id, recorded_at) DO NOTHING
		RETURNING id`,
		t.DeviceID, t.Timestamp, t.TemperatureC, t.HumidityPct, t.Location.Latitude, t.Location.Longitude, t.ReceivedAt,
	).Scan(&id)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return fmt.Errorf("commit duplicate telemetry: %w", commitErr)
		}
		return fmt.Errorf("%w: %s at %s", domain.ErrDuplicateRecord, t.DeviceID, t.Timestamp.Format(time.RFC3339))
	case err != nil:
		return fmt.Errorf("insert telemetry: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit telemetry: %w", err)
	}
	return nil
}

// History returns readings ordered oldest-first for charting. The index is
// walked newest-first so that a LIMIT keeps the most recent readings rather than
// the oldest ones, and the page is reversed before returning.
func (r *TelemetryRepository) History(ctx context.Context, q HistoryQuery) (HistoryPage, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+telemetryColumns+`
		FROM telemetry
		WHERE device_id = $1 AND recorded_at >= $2 AND recorded_at <= $3
		ORDER BY recorded_at DESC
		LIMIT $4 OFFSET $5`,
		q.DeviceID, q.From, q.To, q.Limit+1, q.Offset,
	)
	if err != nil {
		return HistoryPage{}, fmt.Errorf("query telemetry history: %w", err)
	}
	defer rows.Close()

	readings := make([]domain.Telemetry, 0, q.Limit)
	for rows.Next() {
		reading, err := scanTelemetry(rows)
		if err != nil {
			return HistoryPage{}, err
		}
		readings = append(readings, reading)
	}
	if err := rows.Err(); err != nil {
		return HistoryPage{}, fmt.Errorf("iterate telemetry history: %w", err)
	}

	page := HistoryPage{}
	if len(readings) > q.Limit {
		page.HasMore = true
		readings = readings[:q.Limit]
	}

	for i, j := 0, len(readings)-1; i < j; i, j = i+1, j-1 {
		readings[i], readings[j] = readings[j], readings[i]
	}
	page.Readings = readings

	return page, nil
}

func (r *TelemetryRepository) LatestForDevice(ctx context.Context, deviceID string) (domain.Telemetry, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT `+telemetryColumns+`
		FROM telemetry
		WHERE device_id = $1
		ORDER BY recorded_at DESC
		LIMIT 1`, deviceID)

	reading, err := scanTelemetry(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Telemetry{}, fmt.Errorf("%w: no telemetry for %s", domain.ErrDeviceNotFound, deviceID)
	}
	if err != nil {
		return domain.Telemetry{}, err
	}
	return reading, nil
}

// LatestForAllDevices resolves the newest reading per device in one index-only
// DISTINCT ON scan instead of one query per device.
func (r *TelemetryRepository) LatestForAllDevices(ctx context.Context) ([]domain.Telemetry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT ON (device_id) `+telemetryColumns+`
		FROM telemetry
		ORDER BY device_id, recorded_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("query latest telemetry: %w", err)
	}
	defer rows.Close()

	readings := make([]domain.Telemetry, 0, 8)
	for rows.Next() {
		reading, err := scanTelemetry(rows)
		if err != nil {
			return nil, err
		}
		readings = append(readings, reading)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest telemetry: %w", err)
	}
	return readings, nil
}

func scanTelemetry(row scanner) (domain.Telemetry, error) {
	var t domain.Telemetry
	err := row.Scan(
		&t.DeviceID,
		&t.Timestamp,
		&t.TemperatureC,
		&t.HumidityPct,
		&t.Location.Latitude,
		&t.Location.Longitude,
		&t.ReceivedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Telemetry{}, err
		}
		return domain.Telemetry{}, fmt.Errorf("scan telemetry: %w", err)
	}

	t.Timestamp = t.Timestamp.UTC()
	t.ReceivedAt = t.ReceivedAt.UTC()
	return t, nil
}

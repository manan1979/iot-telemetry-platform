package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const (
	MinTemperatureC = -80.0
	MaxTemperatureC = 80.0
	MinHumidityPct  = 0.0
	MaxHumidityPct  = 100.0
)

var deviceIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

var (
	ErrMalformedPayload = errors.New("malformed telemetry payload")
	ErrDeviceIDMismatch = errors.New("payload device_id does not match topic device_id")
)

type FieldError struct {
	Field  string
	Reason string
}

func (e FieldError) Error() string {
	return fmt.Sprintf("field %s: %s", e.Field, e.Reason)
}

// Validator turns raw MQTT payloads into validated telemetry. Bounds are kept
// here rather than in the ingestion layer so the HTTP layer and the tests share
// exactly one definition of "valid".
type Validator struct {
	// MaxFutureSkew tolerates clock drift between devices and the backend.
	MaxFutureSkew time.Duration
	// MaxAge rejects replayed or badly backdated readings.
	MaxAge time.Duration
	Now    func() time.Time
}

func NewValidator() Validator {
	return Validator{
		MaxFutureSkew: 2 * time.Minute,
		MaxAge:        24 * time.Hour,
		Now:           time.Now,
	}
}

type telemetryPayload struct {
	DeviceID     *string  `json:"device_id"`
	Timestamp    *string  `json:"timestamp"`
	TemperatureC *float64 `json:"temperature_c"`
	HumidityPct  *float64 `json:"humidity_pct"`
	Location     *struct {
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	} `json:"location"`
}

// Validate parses payload and checks every field. topicDeviceID is the device id
// extracted from the MQTT topic; an empty value skips the cross-check.
func (v Validator) Validate(topicDeviceID string, payload []byte) (Telemetry, error) {
	var wire telemetryPayload
	if err := json.Unmarshal(payload, &wire); err != nil {
		return Telemetry{}, fmt.Errorf("%w: %v", ErrMalformedPayload, err)
	}

	var errs []error

	deviceID := ""
	switch {
	case wire.DeviceID == nil:
		errs = append(errs, FieldError{"device_id", "is required"})
	default:
		deviceID = strings.ToLower(strings.TrimSpace(*wire.DeviceID))
		if !deviceIDPattern.MatchString(deviceID) {
			errs = append(errs, FieldError{"device_id", fmt.Sprintf("%q must match %s", *wire.DeviceID, deviceIDPattern)})
		}
	}

	now := v.Now().UTC()
	var timestamp time.Time
	switch {
	case wire.Timestamp == nil:
		errs = append(errs, FieldError{"timestamp", "is required"})
	default:
		parsed, err := time.Parse(time.RFC3339, *wire.Timestamp)
		switch {
		case err != nil:
			errs = append(errs, FieldError{"timestamp", fmt.Sprintf("%q is not RFC3339", *wire.Timestamp)})
		case parsed.After(now.Add(v.MaxFutureSkew)):
			errs = append(errs, FieldError{"timestamp", "is too far in the future"})
		case parsed.Before(now.Add(-v.MaxAge)):
			errs = append(errs, FieldError{"timestamp", "is older than the accepted window"})
		default:
			timestamp = parsed.UTC()
		}
	}

	temperature := checkRange(&errs, "temperature_c", wire.TemperatureC, MinTemperatureC, MaxTemperatureC)
	humidity := checkRange(&errs, "humidity_pct", wire.HumidityPct, MinHumidityPct, MaxHumidityPct)

	var location Location
	if wire.Location == nil {
		errs = append(errs, FieldError{"location", "is required"})
	} else {
		location.Latitude = checkRange(&errs, "location.latitude", wire.Location.Latitude, -90, 90)
		location.Longitude = checkRange(&errs, "location.longitude", wire.Location.Longitude, -180, 180)
	}

	if topicDeviceID != "" && deviceID != "" && !strings.EqualFold(topicDeviceID, deviceID) {
		errs = append(errs, fmt.Errorf("%w: topic=%q payload=%q", ErrDeviceIDMismatch, topicDeviceID, deviceID))
	}

	if err := errors.Join(errs...); err != nil {
		return Telemetry{}, err
	}

	return Telemetry{
		DeviceID:     deviceID,
		Timestamp:    timestamp,
		TemperatureC: temperature,
		HumidityPct:  humidity,
		Location:     location,
		ReceivedAt:   now,
	}, nil
}

func checkRange(errs *[]error, field string, value *float64, min, max float64) float64 {
	if value == nil {
		*errs = append(*errs, FieldError{field, "is required"})
		return 0
	}
	v := *value
	if math.IsNaN(v) || math.IsInf(v, 0) {
		*errs = append(*errs, FieldError{field, "must be a finite number"})
		return 0
	}
	if v < min || v > max {
		*errs = append(*errs, FieldError{field, fmt.Sprintf("%v is outside [%v, %v]", v, min, max)})
		return 0
	}
	return v
}

func round(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}

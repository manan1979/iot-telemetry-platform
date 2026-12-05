package domain

import (
	"errors"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC)

func testValidator() Validator {
	v := NewValidator()
	v.Now = func() time.Time { return fixedNow }
	return v
}

const validPayload = `{
  "device_id": "sensor-001",
  "timestamp": "2026-12-01T09:15:00Z",
  "temperature_c": 24.6,
  "humidity_pct": 58.2,
  "location": {"latitude": 12.9716, "longitude": 77.5946}
}`

func TestValidateAcceptsWellFormedPayload(t *testing.T) {
	got, err := testValidator().Validate("sensor-001", []byte(validPayload))
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if got.DeviceID != "sensor-001" {
		t.Errorf("DeviceID = %q", got.DeviceID)
	}
	if !got.Timestamp.Equal(fixedNow) {
		t.Errorf("Timestamp = %s, want %s", got.Timestamp, fixedNow)
	}
	if got.TemperatureC != 24.6 || got.HumidityPct != 58.2 {
		t.Errorf("readings = %v/%v", got.TemperatureC, got.HumidityPct)
	}
	if got.Location.Latitude != 12.9716 || got.Location.Longitude != 77.5946 {
		t.Errorf("location = %+v", got.Location)
	}
	if !got.ReceivedAt.Equal(fixedNow) {
		t.Errorf("ReceivedAt = %s, want %s", got.ReceivedAt, fixedNow)
	}
}

func TestValidateAcceptsZeroValuedReadings(t *testing.T) {
	payload := `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":0,"humidity_pct":0,"location":{"latitude":0,"longitude":0}}`

	got, err := testValidator().Validate("sensor-001", []byte(payload))
	if err != nil {
		t.Fatalf("Validate() error = %v, want nil for legitimate zero readings", err)
	}
	if got.TemperatureC != 0 || got.HumidityPct != 0 {
		t.Errorf("zero readings mangled: %+v", got)
	}
}

func TestValidateRejectsMalformedJSON(t *testing.T) {
	for name, payload := range map[string]string{
		"truncated object": `{"device_id": "sensor-001"`,
		"not an object":    `"sensor-001"`,
		"empty":            ``,
		"array":            `[]`,
		"wrong field type": `{"device_id": 1, "timestamp": "2026-12-01T09:15:00Z"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := testValidator().Validate("sensor-001", []byte(payload))
			if !errors.Is(err, ErrMalformedPayload) {
				t.Fatalf("error = %v, want ErrMalformedPayload", err)
			}
		})
	}
}

func TestValidateRejectsInvalidFields(t *testing.T) {
	tests := map[string]string{
		"missing device id":      `{"timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"invalid device id":      `{"device_id":"sensor 001!","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"missing timestamp":      `{"device_id":"sensor-001","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"non rfc3339 timestamp":  `{"device_id":"sensor-001","timestamp":"01-12-2026 09:15","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"timestamp in future":    `{"device_id":"sensor-001","timestamp":"2026-12-01T10:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"timestamp too old":      `{"device_id":"sensor-001","timestamp":"2026-11-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"missing temperature":    `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"temperature too high":   `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":181,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"temperature too low":    `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":-120,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`,
		"humidity above hundred": `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":120,"location":{"latitude":0,"longitude":0}}`,
		"humidity negative":      `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":-1,"location":{"latitude":0,"longitude":0}}`,
		"missing location":       `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1}`,
		"missing latitude":       `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"longitude":0}}`,
		"latitude out of range":  `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":91,"longitude":0}}`,
		"longitude out of range": `{"device_id":"sensor-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":181}}`,
	}

	for name, payload := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := testValidator().Validate("sensor-001", []byte(payload)); err == nil {
				t.Fatal("Validate() error = nil, want validation error")
			}
		})
	}
}

func TestValidateRejectsTopicPayloadMismatch(t *testing.T) {
	_, err := testValidator().Validate("sensor-002", []byte(validPayload))

	if !errors.Is(err, ErrDeviceIDMismatch) {
		t.Fatalf("error = %v, want ErrDeviceIDMismatch", err)
	}
}

func TestValidateIsCaseInsensitiveOnDeviceID(t *testing.T) {
	payload := `{"device_id":"SENSOR-001","timestamp":"2026-12-01T09:15:00Z","temperature_c":1,"humidity_pct":1,"location":{"latitude":0,"longitude":0}}`

	got, err := testValidator().Validate("sensor-001", []byte(payload))
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if got.DeviceID != "sensor-001" {
		t.Errorf("DeviceID = %q, want normalised lowercase", got.DeviceID)
	}
}

func TestValidateReportsEveryProblemAtOnce(t *testing.T) {
	payload := `{"device_id":"!!","timestamp":"nope","temperature_c":900,"humidity_pct":900,"location":{"latitude":900,"longitude":900}}`

	_, err := testValidator().Validate("sensor-001", []byte(payload))
	if err == nil {
		t.Fatal("Validate() error = nil")
	}

	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("error %T does not wrap multiple errors", err)
	}
	if got := len(joined.Unwrap()); got < 6 {
		t.Errorf("reported %d problems, want at least 6", got)
	}
}

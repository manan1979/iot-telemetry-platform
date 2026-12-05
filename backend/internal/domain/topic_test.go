package domain

import (
	"errors"
	"testing"
)

func TestTopicHelpers(t *testing.T) {
	if got, want := TelemetryTopic("team-a", "sensor-001"), "iot-assessment/team-a/devices/sensor-001/telemetry"; got != want {
		t.Errorf("TelemetryTopic() = %q, want %q", got, want)
	}
	if got, want := TelemetryTopicFilter("team-a"), "iot-assessment/team-a/devices/+/telemetry"; got != want {
		t.Errorf("TelemetryTopicFilter() = %q, want %q", got, want)
	}
}

func TestParseTelemetryTopic(t *testing.T) {
	deviceID, err := ParseTelemetryTopic("team-a", "iot-assessment/team-a/devices/sensor-001/telemetry")
	if err != nil {
		t.Fatalf("ParseTelemetryTopic() error = %v", err)
	}
	if deviceID != "sensor-001" {
		t.Errorf("deviceID = %q", deviceID)
	}
}

func TestParseTelemetryTopicRejectsUnexpectedTopics(t *testing.T) {
	for name, topic := range map[string]string{
		"wrong namespace":   "iot-assessment/other-team/devices/sensor-001/telemetry",
		"wrong root":        "something-else/team-a/devices/sensor-001/telemetry",
		"missing segment":   "iot-assessment/team-a/devices/sensor-001",
		"extra segment":     "iot-assessment/team-a/devices/sensor-001/telemetry/extra",
		"wrong leaf":        "iot-assessment/team-a/devices/sensor-001/status",
		"wrong collection":  "iot-assessment/team-a/gateways/sensor-001/telemetry",
		"invalid device id": "iot-assessment/team-a/devices/-bad id/telemetry",
		"empty device id":   "iot-assessment/team-a/devices//telemetry",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseTelemetryTopic("team-a", topic); !errors.Is(err, ErrInvalidTopic) {
				t.Fatalf("error = %v, want ErrInvalidTopic", err)
			}
		})
	}
}

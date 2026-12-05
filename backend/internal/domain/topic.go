package domain

import (
	"errors"
	"fmt"
	"strings"
)

const topicRoot = "iot-assessment"

var ErrInvalidTopic = errors.New("unexpected telemetry topic")

// TelemetryTopic builds the publish/subscribe topic for one device.
func TelemetryTopic(namespace, deviceID string) string {
	return fmt.Sprintf("%s/%s/devices/%s/telemetry", topicRoot, namespace, deviceID)
}

// TelemetryTopicFilter is the wildcard subscription for a whole namespace.
func TelemetryTopicFilter(namespace string) string {
	return fmt.Sprintf("%s/%s/devices/+/telemetry", topicRoot, namespace)
}

// ParseTelemetryTopic extracts the device id from a telemetry topic and verifies
// that it belongs to the expected namespace. Paho matches wildcards for us, but
// the broker is shared and public, so the topic shape is re-checked here.
func ParseTelemetryTopic(namespace, topic string) (string, error) {
	parts := strings.Split(topic, "/")
	if len(parts) != 5 {
		return "", fmt.Errorf("%w: %q has %d segments, want 5", ErrInvalidTopic, topic, len(parts))
	}
	if parts[0] != topicRoot || parts[2] != "devices" || parts[4] != "telemetry" {
		return "", fmt.Errorf("%w: %q", ErrInvalidTopic, topic)
	}
	if parts[1] != namespace {
		return "", fmt.Errorf("%w: namespace %q does not match configured %q", ErrInvalidTopic, parts[1], namespace)
	}

	deviceID := strings.ToLower(parts[3])
	if !deviceIDPattern.MatchString(deviceID) {
		return "", fmt.Errorf("%w: device id %q is invalid", ErrInvalidTopic, parts[3])
	}

	return deviceID, nil
}

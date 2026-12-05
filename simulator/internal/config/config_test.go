package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.DeviceCount != 3 {
		t.Errorf("DeviceCount = %d, want 3", cfg.DeviceCount)
	}
	if cfg.PublishInterval != 5*time.Second {
		t.Errorf("PublishInterval = %s, want 5s", cfg.PublishInterval)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := map[string]map[string]string{
		"device count above maximum": {"SIM_DEVICE_COUNT": "6"},
		"device count below one":     {"SIM_DEVICE_COUNT": "0"},
		"non numeric device count":   {"SIM_DEVICE_COUNT": "many"},
		"interval too small":         {"SIM_PUBLISH_INTERVAL": "1ms"},
		"unparsable interval":        {"SIM_PUBLISH_INTERVAL": "soon"},
		"inverted latitude bounds":   {"SIM_LAT_MIN": "20", "SIM_LAT_MAX": "10"},
		"latitude out of range":      {"SIM_LAT_MIN": "-200"},
		"humidity above 100":         {"SIM_HUMIDITY_MAX": "140"},
		"namespace with separator":   {"MQTT_NAMESPACE": "team/a"},
		"namespace with wildcard":    {"MQTT_NAMESPACE": "team+a"},
		"device prefix with slash":   {"SIM_DEVICE_PREFIX": "a/b"},
		"invalid qos":                {"SIM_QOS": "9"},
	}

	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			for k, v := range env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want error")
			}
		})
	}
}

func TestTopicFor(t *testing.T) {
	cfg := Config{Namespace: "team-a"}

	got := cfg.TopicFor("sensor-001")
	want := "iot-assessment/team-a/devices/sensor-001/telemetry"

	if got != want {
		t.Errorf("TopicFor() = %q, want %q", got, want)
	}
	if strings.Count(got, "/") != 4 {
		t.Errorf("topic %q should have exactly 4 separators", got)
	}
}

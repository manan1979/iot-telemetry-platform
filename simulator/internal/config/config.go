package config

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Namespace and device prefix become MQTT topic segments, so they must not
// contain separators or wildcards.
var topicSegment = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

const MaxDeviceCount = 5

type Config struct {
	BrokerURL      string
	Namespace      string
	Username       string
	Password       string
	ClientIDPrefix string
	QoS            byte

	DeviceCount     int
	DevicePrefix    string
	PublishInterval time.Duration

	Bounds BoundingBox
	Sensor SensorModel

	RandomSeed int64
}

type BoundingBox struct {
	LatMin, LatMax float64
	LonMin, LonMax float64
}

type SensorModel struct {
	TempMin, TempMax         float64
	TempDrift                float64
	HumidityMin, HumidityMax float64
	HumidityDrift            float64
}

func Load() (Config, error) {
	p := &parser{}

	cfg := Config{
		BrokerURL:      p.str("MQTT_BROKER_URL", "tcp://broker.emqx.io:1883"),
		Namespace:      p.str("MQTT_NAMESPACE", "iot-dev"),
		Username:       p.str("MQTT_USERNAME", ""),
		Password:       p.str("MQTT_PASSWORD", ""),
		ClientIDPrefix: p.str("SIM_CLIENT_ID_PREFIX", "iot-sim"),
		QoS:            byte(p.int("SIM_QOS", 1)),

		DeviceCount:     p.int("SIM_DEVICE_COUNT", 3),
		DevicePrefix:    p.str("SIM_DEVICE_PREFIX", "sensor"),
		PublishInterval: p.duration("SIM_PUBLISH_INTERVAL", 5*time.Second),

		Bounds: BoundingBox{
			LatMin: p.float("SIM_LAT_MIN", 12.89),
			LatMax: p.float("SIM_LAT_MAX", 13.08),
			LonMin: p.float("SIM_LON_MIN", 77.48),
			LonMax: p.float("SIM_LON_MAX", 77.75),
		},
		Sensor: SensorModel{
			TempMin:       p.float("SIM_TEMP_MIN", 15),
			TempMax:       p.float("SIM_TEMP_MAX", 40),
			TempDrift:     p.float("SIM_TEMP_DRIFT", 0.4),
			HumidityMin:   p.float("SIM_HUMIDITY_MIN", 25),
			HumidityMax:   p.float("SIM_HUMIDITY_MAX", 95),
			HumidityDrift: p.float("SIM_HUMIDITY_DRIFT", 1.2),
		},

		RandomSeed: p.int64("SIM_RANDOM_SEED", 0),
	}

	if err := errors.Join(p.errs...); err != nil {
		return Config{}, fmt.Errorf("invalid simulator configuration: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid simulator configuration: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	if c.BrokerURL == "" {
		errs = append(errs, errors.New("MQTT_BROKER_URL must not be empty"))
	}
	if !topicSegment.MatchString(c.Namespace) {
		errs = append(errs, fmt.Errorf("MQTT_NAMESPACE %q must match %s", c.Namespace, topicSegment))
	}
	if !topicSegment.MatchString(c.DevicePrefix) {
		errs = append(errs, fmt.Errorf("SIM_DEVICE_PREFIX %q must match %s", c.DevicePrefix, topicSegment))
	}
	if c.DeviceCount < 1 || c.DeviceCount > MaxDeviceCount {
		errs = append(errs, fmt.Errorf("SIM_DEVICE_COUNT must be between 1 and %d, got %d", MaxDeviceCount, c.DeviceCount))
	}
	if c.PublishInterval < 100*time.Millisecond {
		errs = append(errs, fmt.Errorf("SIM_PUBLISH_INTERVAL must be at least 100ms, got %s", c.PublishInterval))
	}
	if c.QoS > 2 {
		errs = append(errs, fmt.Errorf("SIM_QOS must be 0, 1 or 2, got %d", c.QoS))
	}
	if c.Bounds.LatMin > c.Bounds.LatMax {
		errs = append(errs, errors.New("SIM_LAT_MIN must not exceed SIM_LAT_MAX"))
	}
	if c.Bounds.LonMin > c.Bounds.LonMax {
		errs = append(errs, errors.New("SIM_LON_MIN must not exceed SIM_LON_MAX"))
	}
	if c.Bounds.LatMin < -90 || c.Bounds.LatMax > 90 {
		errs = append(errs, errors.New("latitude bounds must stay within [-90, 90]"))
	}
	if c.Bounds.LonMin < -180 || c.Bounds.LonMax > 180 {
		errs = append(errs, errors.New("longitude bounds must stay within [-180, 180]"))
	}
	if c.Sensor.TempMin >= c.Sensor.TempMax {
		errs = append(errs, errors.New("SIM_TEMP_MIN must be below SIM_TEMP_MAX"))
	}
	if c.Sensor.HumidityMin >= c.Sensor.HumidityMax {
		errs = append(errs, errors.New("SIM_HUMIDITY_MIN must be below SIM_HUMIDITY_MAX"))
	}
	if c.Sensor.HumidityMin < 0 || c.Sensor.HumidityMax > 100 {
		errs = append(errs, errors.New("humidity bounds must stay within [0, 100]"))
	}
	if c.Sensor.TempDrift <= 0 || c.Sensor.HumidityDrift <= 0 {
		errs = append(errs, errors.New("drift values must be positive"))
	}

	return errors.Join(errs...)
}

func (c Config) TopicFor(deviceID string) string {
	return fmt.Sprintf("iot-assessment/%s/devices/%s/telemetry", c.Namespace, deviceID)
}

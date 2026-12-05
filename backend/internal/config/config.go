package config

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

var topicSegment = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type Config struct {
	HTTP      HTTPConfig
	Database  DatabaseConfig
	MQTT      MQTTConfig
	WebSocket WebSocketConfig
	Telemetry TelemetryConfig
	Log       LogConfig

	ShutdownTimeout time.Duration
}

type HTTPConfig struct {
	Addr           string
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	AllowedOrigins []string
}

type DatabaseConfig struct {
	URL             string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
	ConnectTimeout  time.Duration
}

type MQTTConfig struct {
	BrokerURL      string
	Namespace      string
	Username       string
	Password       string
	ClientIDPrefix string
	QoS            byte
	Workers        int
	QueueSize      int
}

type WebSocketConfig struct {
	PingInterval     time.Duration
	PongTimeout      time.Duration
	WriteTimeout     time.Duration
	ClientBufferSize int
}

type TelemetryConfig struct {
	OnlineThreshold time.Duration
	DefaultWindow   time.Duration
	MaxWindow       time.Duration
	DefaultLimit    int
	MaxLimit        int
}

type LogConfig struct {
	Level  string
	Format string
}

func Load() (Config, error) {
	p := &parser{}

	cfg := Config{
		HTTP: HTTPConfig{
			Addr:           p.str("HTTP_ADDR", ":8080"),
			ReadTimeout:    p.duration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:   p.duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
			AllowedOrigins: p.list("CORS_ALLOWED_ORIGINS", []string{"http://localhost:5173"}),
		},
		Database: DatabaseConfig{
			URL:             p.str("DATABASE_URL", ""),
			MaxConns:        int32(p.int("DB_MAX_CONNS", 10)),
			MinConns:        int32(p.int("DB_MIN_CONNS", 2)),
			MaxConnLifetime: p.duration("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime: p.duration("DB_MAX_CONN_IDLE_TIME", 5*time.Minute),
			ConnectTimeout:  p.duration("DB_CONNECT_TIMEOUT", 30*time.Second),
		},
		MQTT: MQTTConfig{
			BrokerURL:      p.str("MQTT_BROKER_URL", "tcp://broker.emqx.io:1883"),
			Namespace:      p.str("MQTT_NAMESPACE", "iot-dev"),
			Username:       p.str("MQTT_USERNAME", ""),
			Password:       p.str("MQTT_PASSWORD", ""),
			ClientIDPrefix: p.str("MQTT_CLIENT_ID_PREFIX", "iot-backend"),
			QoS:            byte(p.int("MQTT_QOS", 1)),
			Workers:        p.int("MQTT_INGEST_WORKERS", 4),
			QueueSize:      p.int("MQTT_INGEST_QUEUE_SIZE", 1024),
		},
		WebSocket: WebSocketConfig{
			PingInterval:     p.duration("WS_PING_INTERVAL", 20*time.Second),
			PongTimeout:      p.duration("WS_PONG_TIMEOUT", 60*time.Second),
			WriteTimeout:     p.duration("WS_WRITE_TIMEOUT", 10*time.Second),
			ClientBufferSize: p.int("WS_CLIENT_BUFFER_SIZE", 256),
		},
		Telemetry: TelemetryConfig{
			OnlineThreshold: p.duration("DEVICE_ONLINE_THRESHOLD", 20*time.Second),
			DefaultWindow:   p.duration("TELEMETRY_DEFAULT_WINDOW", time.Hour),
			MaxWindow:       p.duration("TELEMETRY_MAX_WINDOW", 24*time.Hour),
			DefaultLimit:    p.int("TELEMETRY_DEFAULT_LIMIT", 1000),
			MaxLimit:        p.int("TELEMETRY_MAX_LIMIT", 5000),
		},
		Log: LogConfig{
			Level:  p.str("LOG_LEVEL", "info"),
			Format: p.str("LOG_FORMAT", "json"),
		},
		ShutdownTimeout: p.duration("SHUTDOWN_TIMEOUT", 15*time.Second),
	}

	if err := errors.Join(p.errs...); err != nil {
		return Config{}, fmt.Errorf("invalid backend configuration: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("invalid backend configuration: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	var errs []error

	if c.Database.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.Database.MinConns < 0 || c.Database.MaxConns < 1 || c.Database.MinConns > c.Database.MaxConns {
		errs = append(errs, errors.New("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS"))
	}
	if c.HTTP.Addr == "" {
		errs = append(errs, errors.New("HTTP_ADDR is required"))
	}
	if len(c.HTTP.AllowedOrigins) == 0 {
		errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must list at least one origin"))
	}
	if !topicSegment.MatchString(c.MQTT.Namespace) {
		errs = append(errs, fmt.Errorf("MQTT_NAMESPACE %q must match %s", c.MQTT.Namespace, topicSegment))
	}
	if c.MQTT.BrokerURL == "" {
		errs = append(errs, errors.New("MQTT_BROKER_URL is required"))
	}
	if c.MQTT.QoS > 2 {
		errs = append(errs, fmt.Errorf("MQTT_QOS must be 0, 1 or 2, got %d", c.MQTT.QoS))
	}
	if c.MQTT.Workers < 1 {
		errs = append(errs, errors.New("MQTT_INGEST_WORKERS must be at least 1"))
	}
	if c.MQTT.QueueSize < 1 {
		errs = append(errs, errors.New("MQTT_INGEST_QUEUE_SIZE must be at least 1"))
	}
	if c.WebSocket.ClientBufferSize < 1 {
		errs = append(errs, errors.New("WS_CLIENT_BUFFER_SIZE must be at least 1"))
	}
	if c.WebSocket.PongTimeout <= c.WebSocket.PingInterval {
		errs = append(errs, errors.New("WS_PONG_TIMEOUT must exceed WS_PING_INTERVAL"))
	}
	if c.Telemetry.OnlineThreshold <= 0 {
		errs = append(errs, errors.New("DEVICE_ONLINE_THRESHOLD must be positive"))
	}
	if c.Telemetry.DefaultWindow <= 0 || c.Telemetry.MaxWindow < c.Telemetry.DefaultWindow {
		errs = append(errs, errors.New("TELEMETRY_MAX_WINDOW must be at least TELEMETRY_DEFAULT_WINDOW"))
	}
	if c.Telemetry.DefaultLimit < 1 || c.Telemetry.MaxLimit < c.Telemetry.DefaultLimit {
		errs = append(errs, errors.New("TELEMETRY_MAX_LIMIT must be at least TELEMETRY_DEFAULT_LIMIT"))
	}

	return errors.Join(errs...)
}

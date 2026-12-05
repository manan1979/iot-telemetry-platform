package config

import (
	"testing"
	"time"
)

const validDSN = "postgres://iot:iot@localhost:5432/iot?sslmode=disable"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", validDSN)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTP.Addr != ":8080" {
		t.Errorf("HTTP.Addr = %q", cfg.HTTP.Addr)
	}
	if cfg.Telemetry.DefaultWindow != time.Hour {
		t.Errorf("DefaultWindow = %s, want 1h", cfg.Telemetry.DefaultWindow)
	}
	if cfg.Telemetry.OnlineThreshold != 20*time.Second {
		t.Errorf("OnlineThreshold = %s, want 20s", cfg.Telemetry.OnlineThreshold)
	}
	if cfg.MQTT.Workers != 4 || cfg.MQTT.QueueSize != 1024 {
		t.Errorf("ingest pool = %d workers / %d queue", cfg.MQTT.Workers, cfg.MQTT.QueueSize)
	}
	if got := cfg.HTTP.AllowedOrigins; len(got) != 1 || got[0] != "http://localhost:5173" {
		t.Errorf("AllowedOrigins = %v", got)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want a missing DATABASE_URL error")
	}
}

func TestLoadParsesOriginList(t *testing.T) {
	t.Setenv("DATABASE_URL", validDSN)
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:3000 , http://localhost:5173 ,, ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := []string{"http://localhost:3000", "http://localhost:5173"}
	if len(cfg.HTTP.AllowedOrigins) != len(want) {
		t.Fatalf("AllowedOrigins = %v, want %v", cfg.HTTP.AllowedOrigins, want)
	}
	for i, origin := range want {
		if cfg.HTTP.AllowedOrigins[i] != origin {
			t.Errorf("AllowedOrigins[%d] = %q, want %q", i, cfg.HTTP.AllowedOrigins[i], origin)
		}
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := map[string]map[string]string{
		"namespace with separator":  {"MQTT_NAMESPACE": "team/a"},
		"namespace with wildcard":   {"MQTT_NAMESPACE": "team#a"},
		"invalid qos":               {"MQTT_QOS": "7"},
		"no ingest workers":         {"MQTT_INGEST_WORKERS": "0"},
		"zero queue":                {"MQTT_INGEST_QUEUE_SIZE": "0"},
		"unparsable duration":       {"DEVICE_ONLINE_THRESHOLD": "soon"},
		"pong timeout below ping":   {"WS_PING_INTERVAL": "30s", "WS_PONG_TIMEOUT": "10s"},
		"zero client buffer":        {"WS_CLIENT_BUFFER_SIZE": "0"},
		"max window below default":  {"TELEMETRY_DEFAULT_WINDOW": "6h", "TELEMETRY_MAX_WINDOW": "1h"},
		"max limit below default":   {"TELEMETRY_DEFAULT_LIMIT": "5000", "TELEMETRY_MAX_LIMIT": "100"},
		"min conns above max conns": {"DB_MIN_CONNS": "20", "DB_MAX_CONNS": "5"},
		"empty cors list":           {"CORS_ALLOWED_ORIGINS": " , "},
	}

	for name, env := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", validDSN)
			for key, value := range env {
				t.Setenv(key, value)
			}

			if _, err := Load(); err == nil {
				t.Fatal("Load() error = nil, want a validation error")
			}
		})
	}
}

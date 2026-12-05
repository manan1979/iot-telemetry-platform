package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	backend "github.com/manan1979/iot-telemetry-platform/backend"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/config"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/database"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/httpapi/handlers"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/mqttingest"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/repository"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/service"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/websocket"
)

func main() {
	if err := run(); err != nil {
		slog.Error("backend exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.Log)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, database.PoolConfig{
		URL:             cfg.Database.URL,
		MaxConns:        cfg.Database.MaxConns,
		MinConns:        cfg.Database.MinConns,
		MaxConnLifetime: cfg.Database.MaxConnLifetime,
		MaxConnIdleTime: cfg.Database.MaxConnIdleTime,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool, backend.Migrations, logger); err != nil {
		return err
	}

	deviceRepo := repository.NewDeviceRepository(pool)
	telemetryRepo := repository.NewTelemetryRepository(pool)

	hub := websocket.NewHub(logger)
	hubCtx, stopHub := context.WithCancel(context.Background())
	defer stopHub()

	var background sync.WaitGroup
	background.Add(1)
	go func() {
		defer background.Done()
		hub.Run(hubCtx)
	}()

	ingest := service.NewIngest(cfg.MQTT.Namespace, domain.NewValidator(), telemetryRepo, hub, 5*time.Second, logger)

	devices := service.NewDevices(deviceRepo, telemetryRepo, service.Limits{
		OnlineThreshold: cfg.Telemetry.OnlineThreshold,
		DefaultWindow:   cfg.Telemetry.DefaultWindow,
		MaxWindow:       cfg.Telemetry.MaxWindow,
		DefaultLimit:    cfg.Telemetry.DefaultLimit,
		MaxLimit:        cfg.Telemetry.MaxLimit,
	})

	subscriber := mqttingest.New(mqttingest.Options{
		BrokerURL:      cfg.MQTT.BrokerURL,
		ClientID:       fmt.Sprintf("%s-%d", cfg.MQTT.ClientIDPrefix, rand.Int63()),
		Namespace:      cfg.MQTT.Namespace,
		Username:       cfg.MQTT.Username,
		Password:       cfg.MQTT.Password,
		QoS:            cfg.MQTT.QoS,
		Workers:        cfg.MQTT.Workers,
		QueueSize:      cfg.MQTT.QueueSize,
		ConnectTimeout: 10 * time.Second,
	}, ingest, logger)

	if err := subscriber.Start(ctx); err != nil {
		// A broker outage must not stop the API: history and the dashboard stay
		// available, and paho keeps retrying in the background.
		logger.Error("mqtt ingestion unavailable at startup", "error", err)
	}

	router := httpapi.NewRouter(httpapi.Dependencies{
		Devices: handlers.NewDevices(devices, logger),
		Health:  handlers.NewHealth(pool, ingest, subscriber, hub, logger),
		WebSocket: websocket.NewHandler(hub, websocket.Config{
			PingInterval:     cfg.WebSocket.PingInterval,
			PongTimeout:      cfg.WebSocket.PongTimeout,
			WriteTimeout:     cfg.WebSocket.WriteTimeout,
			ClientBufferSize: cfg.WebSocket.ClientBufferSize,
		}, cfg.HTTP.AllowedOrigins, logger),
		AllowedOrigins: cfg.HTTP.AllowedOrigins,
		Logger:         logger,
	})

	server := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           router,
		ReadHeaderTimeout: cfg.HTTP.ReadTimeout,
		// WriteTimeout is deliberately left unset: it would cap the lifetime of
		// every websocket connection. Idle websockets are instead policed by
		// the hub's ping/pong deadlines.
		IdleTimeout: 90 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTP.Addr, "origins", cfg.HTTP.AllowedOrigins)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
	}()

	select {
	case err := <-serverErrors:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown", "error", err)
	}

	subscriber.Stop(cfg.ShutdownTimeout / 2)
	stopHub()
	background.Wait()

	logger.Info("backend stopped")
	return nil
}

func newLogger(cfg config.LogConfig) *slog.Logger {
	level := slog.LevelInfo
	if err := level.UnmarshalText([]byte(cfg.Level)); err != nil {
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(cfg.Format, "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

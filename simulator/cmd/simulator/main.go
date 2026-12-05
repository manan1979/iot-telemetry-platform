package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/manan1979/iot-telemetry-platform/simulator/internal/config"
	"github.com/manan1979/iot-telemetry-platform/simulator/internal/device"
	"github.com/manan1979/iot-telemetry-platform/simulator/internal/mqttclient"
)

func main() {
	if err := run(); err != nil {
		slog.Error("simulator exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	logger := newLogger()
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	seed := cfg.RandomSeed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	devices := device.NewFleet(cfg, seed)

	connectCtx, cancelConnect := context.WithTimeout(ctx, 30*time.Second)
	defer cancelConnect()

	client, err := mqttclient.Connect(connectCtx, mqttclient.Options{
		BrokerURL:      cfg.BrokerURL,
		ClientID:       fmt.Sprintf("%s-%d", cfg.ClientIDPrefix, rand.New(rand.NewSource(seed)).Int63()),
		Username:       cfg.Username,
		Password:       cfg.Password,
		QoS:            cfg.QoS,
		ConnectTimeout: 10 * time.Second,
		PublishTimeout: 5 * time.Second,
	}, logger)
	if err != nil {
		return err
	}

	logger.Info("simulator starting",
		"devices", len(devices),
		"namespace", cfg.Namespace,
		"interval", cfg.PublishInterval.String(),
		"seed", seed,
	)

	device.Run(ctx, devices, client, cfg.TopicFor, cfg.PublishInterval, logger)

	client.Close(2 * time.Second)
	logger.Info("simulator stopped")

	return nil
}

func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if err := level.UnmarshalText([]byte(os.Getenv("LOG_LEVEL"))); err != nil {
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(os.Getenv("LOG_FORMAT"), "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

package mqttclient

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type Options struct {
	BrokerURL      string
	ClientID       string
	Username       string
	Password       string
	QoS            byte
	ConnectTimeout time.Duration
	PublishTimeout time.Duration
}

type Client struct {
	client paho.Client
	qos    byte
	wait   time.Duration
	logger *slog.Logger
}

// Connect establishes the broker session. Paho keeps retrying in the background
// after a drop, so a transient broker outage never terminates the simulator.
func Connect(ctx context.Context, opts Options, logger *slog.Logger) (*Client, error) {
	pahoOpts := paho.NewClientOptions().
		AddBroker(opts.BrokerURL).
		SetClientID(opts.ClientID).
		SetUsername(opts.Username).
		SetPassword(opts.Password).
		SetCleanSession(true).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5 * time.Second).
		SetMaxReconnectInterval(30 * time.Second).
		SetConnectTimeout(opts.ConnectTimeout).
		SetKeepAlive(30 * time.Second).
		SetWriteTimeout(opts.PublishTimeout)

	pahoOpts.OnConnect = func(paho.Client) {
		logger.Info("mqtt connected", "broker", opts.BrokerURL, "client_id", opts.ClientID)
	}
	pahoOpts.OnConnectionLost = func(_ paho.Client, err error) {
		logger.Warn("mqtt connection lost, reconnecting", "error", err)
	}
	pahoOpts.OnReconnecting = func(paho.Client, *paho.ClientOptions) {
		logger.Info("mqtt reconnecting", "broker", opts.BrokerURL)
	}

	client := paho.NewClient(pahoOpts)

	// Connect-retry keeps the token pending while paho retries, so the first
	// attempt gets a bounded window. After that the simulator starts anyway and
	// its publishes fail softly until the broker accepts the session.
	token := client.Connect()
	select {
	case <-ctx.Done():
		client.Disconnect(0)
		return nil, ctx.Err()

	case <-token.Done():
		if err := token.Error(); err != nil {
			client.Disconnect(0)
			return nil, fmt.Errorf("connect to %s: %w", opts.BrokerURL, err)
		}

	case <-time.After(opts.ConnectTimeout):
		logger.Warn("mqtt broker not reachable yet, retrying in the background", "broker", opts.BrokerURL)
	}

	return &Client{client: client, qos: opts.QoS, wait: opts.PublishTimeout, logger: logger}, nil
}

var ErrNotConnected = errors.New("mqtt client is not connected")

func (c *Client) Publish(ctx context.Context, topic string, payload []byte) error {
	if !c.client.IsConnected() {
		return ErrNotConnected
	}

	token := c.client.Publish(topic, c.qos, false, payload)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	case <-time.After(c.wait):
		return fmt.Errorf("publish to %s: %w", topic, context.DeadlineExceeded)
	}
}

func (c *Client) Close(graceperiod time.Duration) {
	c.client.Disconnect(uint(graceperiod.Milliseconds()))
}

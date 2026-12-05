package mqttingest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

// ErrConnectPending means the first connection attempt did not complete in
// time. Ingestion is not dead: the client keeps retrying and resubscribes from
// OnConnect once the broker answers.
var ErrConnectPending = errors.New("mqtt broker not reachable yet, retrying in the background")

type Handler interface {
	Handle(ctx context.Context, topic string, payload []byte)
}

type Options struct {
	BrokerURL      string
	ClientID       string
	Namespace      string
	Username       string
	Password       string
	QoS            byte
	Workers        int
	QueueSize      int
	ConnectTimeout time.Duration
}

type message struct {
	topic   string
	payload []byte
}

// Subscriber bridges the MQTT client's callback goroutines and a bounded worker
// pool. The callback only enqueues, so a slow database never stalls the broker
// connection or triggers keepalive timeouts.
type Subscriber struct {
	opts    Options
	handler Handler
	logger  *slog.Logger

	client paho.Client
	wg     sync.WaitGroup

	// queueMu guards the queue against the shutdown race: paho can still be
	// dispatching a callback while Stop closes the channel.
	queueMu sync.RWMutex
	queue   chan message
	closed  bool

	dropped  atomic.Int64
	received atomic.Int64
}

func New(opts Options, handler Handler, logger *slog.Logger) *Subscriber {
	return &Subscriber{
		opts:    opts,
		handler: handler,
		logger:  logger,
		queue:   make(chan message, opts.QueueSize),
	}
}

func (s *Subscriber) Start(ctx context.Context) error {
	topicFilter := domain.TelemetryTopicFilter(s.opts.Namespace)

	// Workers outlive ctx cancellation on purpose: Stop drains the queue, and
	// each write carries its own timeout.
	s.startWorkers(context.WithoutCancel(ctx))

	opts := paho.NewClientOptions().
		AddBroker(s.opts.BrokerURL).
		SetClientID(s.opts.ClientID).
		SetUsername(s.opts.Username).
		SetPassword(s.opts.Password).
		SetCleanSession(true).
		SetOrderMatters(false).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5 * time.Second).
		SetMaxReconnectInterval(30 * time.Second).
		SetConnectTimeout(s.opts.ConnectTimeout).
		SetKeepAlive(30 * time.Second)

	// Subscribing from OnConnect covers the initial connect and every
	// reconnect, so a broker restart cannot leave the backend connected but
	// silently unsubscribed.
	opts.OnConnect = func(client paho.Client) {
		token := client.Subscribe(topicFilter, s.opts.QoS, s.enqueue)
		go func() {
			<-token.Done()
			if err := token.Error(); err != nil {
				s.logger.Error("mqtt subscribe failed", "topic", topicFilter, "error", err)
				return
			}
			s.logger.Info("mqtt subscribed", "topic", topicFilter, "qos", s.opts.QoS)
		}()
	}
	opts.OnConnectionLost = func(_ paho.Client, err error) {
		s.logger.Warn("mqtt connection lost, reconnecting", "error", err)
	}
	opts.OnReconnecting = func(paho.Client, *paho.ClientOptions) {
		s.logger.Info("mqtt reconnecting", "broker", s.opts.BrokerURL)
	}

	s.client = paho.NewClient(opts)

	// With connect-retry enabled paho keeps trying in the background and the
	// token stays pending, so the first attempt is given a bounded window and
	// an unreachable broker degrades the service instead of blocking startup.
	token := s.client.Connect()
	select {
	case <-ctx.Done():
		s.Stop(time.Second)
		return ctx.Err()

	case <-token.Done():
		if err := token.Error(); err != nil {
			return fmt.Errorf("connect to mqtt broker %s: %w", s.opts.BrokerURL, err)
		}

	case <-time.After(s.opts.ConnectTimeout):
		return fmt.Errorf("%w: %s", ErrConnectPending, s.opts.BrokerURL)
	}

	s.logger.Info("mqtt ingestion started",
		"broker", s.opts.BrokerURL,
		"client_id", s.opts.ClientID,
		"workers", s.opts.Workers,
	)
	return nil
}

func (s *Subscriber) startWorkers(ctx context.Context) {
	for i := 0; i < s.opts.Workers; i++ {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			for msg := range s.queue {
				s.handler.Handle(ctx, msg.topic, msg.payload)
			}
		}()
	}
}

func (s *Subscriber) enqueue(_ paho.Client, msg paho.Message) {
	s.received.Add(1)

	// paho reuses the message buffer once the callback returns.
	payload := make([]byte, len(msg.Payload()))
	copy(payload, msg.Payload())

	s.queueMu.RLock()
	defer s.queueMu.RUnlock()

	if s.closed {
		s.dropped.Add(1)
		return
	}

	select {
	case s.queue <- message{topic: msg.Topic(), payload: payload}:
	default:
		s.dropped.Add(1)
		s.logger.Warn("ingestion queue full, telemetry dropped", "topic", msg.Topic())
	}
}

// Stop disconnects from the broker, drains whatever is already queued, and
// waits for the workers for at most timeout.
func (s *Subscriber) Stop(timeout time.Duration) {
	if s.client != nil && s.client.IsConnectionOpen() {
		if token := s.client.Unsubscribe(domain.TelemetryTopicFilter(s.opts.Namespace)); token.WaitTimeout(2 * time.Second) {
			if err := token.Error(); err != nil {
				s.logger.Warn("mqtt unsubscribe failed", "error", err)
			}
		}
	}
	if s.client != nil {
		s.client.Disconnect(250)
	}

	s.queueMu.Lock()
	alreadyClosed := s.closed
	s.closed = true
	if !alreadyClosed {
		close(s.queue)
	}
	s.queueMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		s.logger.Info("mqtt ingestion stopped",
			"received", s.received.Load(),
			"dropped", s.dropped.Load(),
		)
	case <-time.After(timeout):
		s.logger.Warn("mqtt ingestion shutdown timed out", "queued", len(s.queue))
	}
}

type Stats struct {
	Received   int64 `json:"received"`
	Dropped    int64 `json:"dropped"`
	QueueDepth int   `json:"queue_depth"`
	Connected  bool  `json:"connected"`
}

func (s *Subscriber) Stats() Stats {
	s.queueMu.RLock()
	depth := len(s.queue)
	s.queueMu.RUnlock()

	return Stats{
		Received:   s.received.Load(),
		Dropped:    s.dropped.Load(),
		QueueDepth: depth,
		Connected:  s.client != nil && s.client.IsConnected(),
	}
}

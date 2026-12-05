package mqttingest

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type fakeMessage struct {
	topic   string
	payload []byte
}

func (m fakeMessage) Duplicate() bool   { return false }
func (m fakeMessage) Qos() byte         { return 1 }
func (m fakeMessage) Retained() bool    { return false }
func (m fakeMessage) Topic() string     { return m.topic }
func (m fakeMessage) MessageID() uint16 { return 1 }
func (m fakeMessage) Payload() []byte   { return m.payload }
func (m fakeMessage) Ack()              {}

var _ paho.Message = fakeMessage{}

type recordingHandler struct {
	mu       sync.Mutex
	handled  [][]byte
	topics   []string
	release  chan struct{}
	blocking bool
}

func newRecordingHandler(blocking bool) *recordingHandler {
	return &recordingHandler{release: make(chan struct{}), blocking: blocking}
}

func (h *recordingHandler) Handle(_ context.Context, topic string, payload []byte) {
	if h.blocking {
		<-h.release
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.topics = append(h.topics, topic)
	h.handled = append(h.handled, payload)
}

func (h *recordingHandler) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.handled)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newSubscriber(handler Handler, workers, queueSize int) *Subscriber {
	return New(Options{
		Namespace: "test-ns",
		Workers:   workers,
		QueueSize: queueSize,
		QoS:       1,
	}, handler, discardLogger())
}

func TestEnqueueHandsMessagesToWorkers(t *testing.T) {
	handler := newRecordingHandler(false)
	sub := newSubscriber(handler, 2, 8)
	sub.startWorkers(context.Background())

	for i := 0; i < 5; i++ {
		sub.enqueue(nil, fakeMessage{topic: "iot-assessment/test-ns/devices/sensor-001/telemetry", payload: []byte(`{}`)})
	}
	sub.Stop(2 * time.Second)

	if got := handler.count(); got != 5 {
		t.Errorf("handled %d messages, want 5", got)
	}
	if got := sub.Stats().Received; got != 5 {
		t.Errorf("Stats().Received = %d, want 5", got)
	}
}

func TestEnqueueCopiesPayloadBeforeHandingItOff(t *testing.T) {
	handler := newRecordingHandler(false)
	sub := newSubscriber(handler, 1, 4)
	sub.startWorkers(context.Background())

	buffer := []byte(`{"device_id":"sensor-001"}`)
	sub.enqueue(nil, fakeMessage{topic: "t", payload: buffer})

	// paho reuses its buffer once the callback returns.
	for i := range buffer {
		buffer[i] = 'x'
	}
	sub.Stop(2 * time.Second)

	if got := string(handler.handled[0]); got != `{"device_id":"sensor-001"}` {
		t.Errorf("handler saw %q, want the original payload", got)
	}
}

func TestEnqueueDropsMessagesWhenQueueIsFullInsteadOfBlocking(t *testing.T) {
	handler := newRecordingHandler(true)
	sub := newSubscriber(handler, 1, 1)
	sub.startWorkers(context.Background())

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			sub.enqueue(nil, fakeMessage{topic: "t", payload: []byte(`{}`)})
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("enqueue blocked while the workers were busy")
	}

	if sub.Stats().Dropped == 0 {
		t.Error("Stats().Dropped = 0, want the overflow to be counted")
	}

	close(handler.release)
	sub.Stop(2 * time.Second)
}

func TestStopDrainsQueuedMessages(t *testing.T) {
	handler := newRecordingHandler(true)
	sub := newSubscriber(handler, 1, 16)
	sub.startWorkers(context.Background())

	for i := 0; i < 5; i++ {
		sub.enqueue(nil, fakeMessage{topic: "t", payload: []byte(`{}`)})
	}

	close(handler.release)
	sub.Stop(2 * time.Second)

	if got := handler.count(); got != 5 {
		t.Errorf("drained %d messages, want all 5", got)
	}
}

func TestStopIsIdempotentAndTerminatesWorkers(t *testing.T) {
	handler := newRecordingHandler(false)
	sub := newSubscriber(handler, 3, 4)
	sub.startWorkers(context.Background())

	sub.enqueue(nil, fakeMessage{topic: "t", payload: []byte(`{}`)})

	sub.Stop(2 * time.Second)
	sub.Stop(2 * time.Second)

	if depth := sub.Stats().QueueDepth; depth != 0 {
		t.Errorf("QueueDepth = %d, want 0", depth)
	}
	if sub.Stats().Connected {
		t.Error("Connected = true, want false after Stop")
	}
}

func TestStartDoesNotBlockWhenBrokerIsUnreachable(t *testing.T) {
	sub := New(Options{
		BrokerURL:      "tcp://127.0.0.1:1",
		ClientID:       "test-client",
		Namespace:      "test-ns",
		Workers:        1,
		QueueSize:      1,
		ConnectTimeout: 300 * time.Millisecond,
	}, newRecordingHandler(false), discardLogger())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	started := time.Now()
	err := sub.Start(ctx)
	elapsed := time.Since(started)

	if !errors.Is(err, ErrConnectPending) {
		t.Fatalf("Start() error = %v, want ErrConnectPending", err)
	}
	if elapsed > 3*time.Second {
		t.Errorf("Start() blocked for %s, want it to give up quickly and retry in the background", elapsed)
	}

	sub.Stop(2 * time.Second)
}

func TestEnqueueAfterStopIsDroppedNotPanicked(t *testing.T) {
	handler := newRecordingHandler(false)
	sub := newSubscriber(handler, 2, 8)
	sub.startWorkers(context.Background())

	sub.Stop(2 * time.Second)

	// Mirrors a paho callback that was already in flight when Stop ran.
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub.enqueue(nil, fakeMessage{topic: "t", payload: []byte(`{}`)})
		}()
	}
	wg.Wait()

	if got := sub.Stats().Dropped; got != 20 {
		t.Errorf("Stats().Dropped = %d, want 20", got)
	}
	if handler.count() != 0 {
		t.Errorf("handler received %d messages after Stop, want 0", handler.count())
	}
}

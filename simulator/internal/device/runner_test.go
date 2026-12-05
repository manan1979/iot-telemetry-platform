package device

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/manan1979/iot-telemetry-platform/simulator/internal/telemetry"
)

type recordingPublisher struct {
	mu       sync.Mutex
	messages map[string][][]byte
	err      error
}

func newRecordingPublisher(err error) *recordingPublisher {
	return &recordingPublisher{messages: make(map[string][][]byte), err: err}
}

func (p *recordingPublisher) Publish(_ context.Context, topic string, payload []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.messages[topic] = append(p.messages[topic], payload)
	return p.err
}

func (p *recordingPublisher) count(topic string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.messages[topic])
}

func (p *recordingPublisher) topics() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	topics := make([]string, 0, len(p.messages))
	for topic := range p.messages {
		topics = append(topics, topic)
	}
	return topics
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func topicFor(deviceID string) string {
	return "iot-assessment/test/devices/" + deviceID + "/telemetry"
}

func TestRunPublishesImmediatelyAndOnEveryTick(t *testing.T) {
	pub := newRecordingPublisher(nil)
	devices := NewFleet(testConfig(), 5)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()

	Run(ctx, devices, pub, topicFor, 25*time.Millisecond, discardLogger())

	for _, d := range devices {
		if got := pub.count(topicFor(d.ID())); got < 3 {
			t.Errorf("device %s published %d times, want at least 3", d.ID(), got)
		}
	}
	if got := len(pub.topics()); got != len(devices) {
		t.Errorf("published to %d topics, want %d", got, len(devices))
	}
}

func TestRunStopsAllGoroutinesOnContextCancel(t *testing.T) {
	pub := newRecordingPublisher(nil)
	devices := NewFleet(testConfig(), 5)

	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		Run(ctx, devices, pub, topicFor, 10*time.Millisecond, discardLogger())
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}

	// Allow the scheduler to reap the finished goroutines before comparing.
	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutine count grew from %d to %d", before, after)
	}
}

func TestRunKeepsPublishingAfterPublishFailure(t *testing.T) {
	pub := newRecordingPublisher(errors.New("broker unreachable"))
	devices := NewFleet(testConfig(), 5)[:1]

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Millisecond)
	defer cancel()

	Run(ctx, devices, pub, topicFor, 20*time.Millisecond, discardLogger())

	if got := pub.count(topicFor(devices[0].ID())); got < 3 {
		t.Errorf("published %d times despite errors, want at least 3", got)
	}
}

func TestRunPayloadIsValidTelemetry(t *testing.T) {
	pub := newRecordingPublisher(nil)
	devices := NewFleet(testConfig(), 5)[:1]

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	Run(ctx, devices, pub, topicFor, time.Second, discardLogger())

	pub.mu.Lock()
	payloads := pub.messages[topicFor(devices[0].ID())]
	pub.mu.Unlock()

	if len(payloads) == 0 {
		t.Fatal("no payload published")
	}

	var reading telemetry.Reading
	if err := json.Unmarshal(payloads[0], &reading); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if reading.DeviceID != devices[0].ID() {
		t.Errorf("device_id = %q, want %q", reading.DeviceID, devices[0].ID())
	}
	if reading.Timestamp.IsZero() {
		t.Error("timestamp is zero")
	}
}

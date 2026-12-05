package websocket

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/manan1979/iot-telemetry-platform/backend/internal/domain"
)

// Hub fans validated telemetry out to every connected dashboard. The client set
// is owned exclusively by Run, so no locking is needed around it; everything
// else talks to the hub through channels.
type Hub struct {
	register   chan *Client
	unregister chan *Client
	broadcast  chan []byte

	clients map[*Client]struct{}
	count   atomic.Int64
	dropped atomic.Int64
	done    chan struct{}

	logger *slog.Logger
}

func NewHub(logger *slog.Logger) *Hub {
	return &Hub{
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan []byte, 256),
		clients:    make(map[*Client]struct{}),
		done:       make(chan struct{}),
		logger:     logger,
	}
}

// Run owns the hub state until ctx is cancelled, then closes every client.
func (h *Hub) Run(ctx context.Context) {
	defer close(h.done)

	for {
		select {
		case <-ctx.Done():
			for client := range h.clients {
				h.remove(client)
			}
			h.logger.Info("websocket hub stopped")
			return

		case client := <-h.register:
			h.clients[client] = struct{}{}
			h.count.Store(int64(len(h.clients)))
			h.logger.Info("websocket client connected", "remote", client.remoteAddr, "clients", len(h.clients))

		case client := <-h.unregister:
			h.remove(client)

		case payload := <-h.broadcast:
			for client := range h.clients {
				select {
				case client.send <- payload:
				default:
					// Slow consumer: drop the connection instead of stalling
					// ingestion for every other client.
					h.dropped.Add(1)
					h.logger.Warn("dropping slow websocket client", "remote", client.remoteAddr)
					h.remove(client)
				}
			}
		}
	}
}

func (h *Hub) remove(client *Client) {
	if _, ok := h.clients[client]; !ok {
		return
	}
	delete(h.clients, client)
	h.count.Store(int64(len(h.clients)))
	client.close()
	h.logger.Debug("websocket client removed", "remote", client.remoteAddr, "clients", len(h.clients))
}

// Publish encodes the event once and hands it to the hub loop. It never blocks:
// if the hub is stopped or its queue is saturated the event is dropped, because
// real-time delivery must not slow down persistence.
func (h *Hub) Publish(event Event) {
	payload, err := event.encode()
	if err != nil {
		h.logger.Error("encode websocket event", "type", event.Type, "error", err)
		return
	}

	select {
	case h.broadcast <- payload:
	case <-h.done:
	default:
		h.dropped.Add(1)
		h.logger.Warn("websocket broadcast queue full, event dropped", "type", event.Type)
	}
}

func (h *Hub) ClientCount() int { return int(h.count.Load()) }

func (h *Hub) DroppedCount() int64 { return h.dropped.Load() }

func (h *Hub) add(client *Client) bool {
	select {
	case h.register <- client:
		return true
	case <-h.done:
		return false
	}
}

func (h *Hub) drop(client *Client) {
	select {
	case h.unregister <- client:
	case <-h.done:
	}
}

// PublishTelemetry is the ingestion-facing entry point; it keeps the service
// layer free of any websocket types.
func (h *Hub) PublishTelemetry(t domain.Telemetry) {
	h.Publish(NewTelemetryEvent(t))
}

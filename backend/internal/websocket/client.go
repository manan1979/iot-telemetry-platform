package websocket

import (
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Client struct {
	conn       *websocket.Conn
	send       chan []byte
	remoteAddr string
	cfg        Config

	closeOnce sync.Once
	logger    *slog.Logger
}

type Config struct {
	PingInterval     time.Duration
	PongTimeout      time.Duration
	WriteTimeout     time.Duration
	ClientBufferSize int
}

func newClient(conn *websocket.Conn, cfg Config, logger *slog.Logger) *Client {
	return &Client{
		conn:       conn,
		send:       make(chan []byte, cfg.ClientBufferSize),
		remoteAddr: conn.RemoteAddr().String(),
		cfg:        cfg,
		logger:     logger,
	}
}

// close is safe to call from the hub loop and from the pumps; the send channel
// is closed exactly once, which terminates writePump.
func (c *Client) close() {
	c.closeOnce.Do(func() { close(c.send) })
}

// readPump consumes incoming frames purely to drive the pong/deadline
// machinery; the dashboard is a read-only consumer.
func (c *Client) readPump(hub *Hub) {
	defer func() {
		hub.drop(c)
		_ = c.conn.Close()
	}()

	c.conn.SetReadLimit(512)
	_ = c.conn.SetReadDeadline(time.Now().Add(c.cfg.PongTimeout))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(c.cfg.PongTimeout))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				c.logger.Debug("websocket read ended", "remote", c.remoteAddr, "error", err)
			}
			return
		}
	}
}

// writePump is the only goroutine that writes to the connection, which is what
// keeps gorilla/websocket's single-writer contract intact.
func (c *Client) writePump() {
	ticker := time.NewTicker(c.cfg.PingInterval)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case payload, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(c.cfg.WriteTimeout))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				c.logger.Debug("websocket write failed", "remote", c.remoteAddr, "error", err)
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(c.cfg.WriteTimeout))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

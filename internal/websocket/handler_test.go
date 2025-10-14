package websocket

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestBackpressureClose(t *testing.T) {
	// Use small outbound buffer to trigger backpressure quickly
	h := New(pubAdapter{}, 1)
	// override timeouts to make test fast
	h.ReadTimeout = 2 * time.Second
	h.WriteTimeout = 2 * time.Second
	h.PingPeriod = 500 * time.Millisecond

	// slow down server writes to trigger backpressure easily
	h.writeDelay = 50 * time.Millisecond
	srv := httptest.NewServer(h)
	defer srv.Close()

	u := "ws" + srv.URL[len("http"):]
	c, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	// Send many messages quickly without reading to build pressure
	msg := map[string]any{"value": "v"}
	for i := 0; i < 50; i++ {
		if err := c.WriteJSON(msg); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}

	// Read until we observe a close or timeout
	deadline := time.Now().Add(2 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for backpressure close")
		}
		_, _, err = c.ReadMessage()
		if err != nil {
			if ce, ok := err.(*websocket.CloseError); ok && ce.Code == 1008 {
				return
			}
			// other read errors acceptable due to abrupt close
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

// pubAdapter implements Publisher with a no-op publish.
type pubAdapter struct{}

func (pubAdapter) Publish(_ context.Context, key, value []byte) error { return nil }

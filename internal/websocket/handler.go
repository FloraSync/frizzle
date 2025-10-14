package websocket

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Publisher interface {
	Publish(ctx context.Context, key, value []byte) error
}

type Message struct {
	Topic     string `json:"topic"`
	Partition int    `json:"partition"`
	Offset    int64  `json:"offset"`
	Key       string `json:"key"`
	Value     string `json:"value"`
}

type Handler struct {
	Pub               Publisher
	OutboundQueueSize int
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	PingPeriod        time.Duration
	upgrader          websocket.Upgrader
	writeDelay        time.Duration // test-only slow down on writes
}

func New(p Publisher, queue int) *Handler {
	return &Handler{
		Pub:               p,
		OutboundQueueSize: queue,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      10 * time.Second,
		PingPeriod:        15 * time.Second,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	out := make(chan Message, h.OutboundQueueSize)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// pong handler to extend read deadlines
	conn.SetReadDeadline(time.Now().Add(h.ReadTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(h.ReadTimeout))
		return nil
	})

	// ping ticker
	go func() {
		ticker := time.NewTicker(h.PingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = conn.WriteControl(websocket.PingMessage, []byte("ping"), time.Now().Add(h.WriteTimeout))
			}
		}
	}()

	// write pump
	errc := make(chan error, 1)
	go func() {
		for m := range out {
			conn.SetWriteDeadline(time.Now().Add(h.WriteTimeout))
			if h.writeDelay > 0 {
				time.Sleep(h.writeDelay)
			}
			if err := conn.WriteJSON(m); err != nil {
				errc <- err
				return
			}
		}
		errc <- nil
	}()

	// read loop
	type inMsg struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	for {
		var im inMsg
		conn.SetReadDeadline(time.Now().Add(h.ReadTimeout))
		if err := conn.ReadJSON(&im); err != nil {
			// close normally
			return
		}
		if im.Key == "" {
			im.Key = uuid.NewString()
		}
		if err := h.Pub.Publish(ctx, []byte(im.Key), []byte(im.Value)); err != nil {
			// produce error; send error to client? For now, ignore per spec silence
		}

		// Attempt echo of produced value back (simulating consumer). Use backpressure bound.
		select {
		case out <- Message{Key: im.Key, Value: im.Value}:
		default:
			// backpressure: close with 1008 and reason
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1008, "backpressure"), time.Now().Add(h.WriteTimeout))
			return
		}
	}
}

var ErrBackpressure = errors.New("backpressure")

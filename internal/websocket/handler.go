package websocket

import (
    "context"
    "errors"
    "net/http"
    "time"

    "github.com/google/uuid"
    "github.com/gorilla/websocket"
    "github.com/FloraSync/frizzle/v2/pkg/logger"
    "github.com/FloraSync/frizzle/v2/pkg/metrics"
)

type Publisher interface {
    Publish(ctx context.Context, key, value []byte) error
}

// Consumer streams messages into the out channel until ctx is done.
type Consumer interface {
    Consume(ctx context.Context, out chan<- Message) error
    Close() error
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
    ConsumerF         func() Consumer // optional per-connection consumer factory
    OutboundQueueSize int
    ReadTimeout       time.Duration
    WriteTimeout      time.Duration
    PingPeriod        time.Duration
    upgrader          websocket.Upgrader
    writeDelay        time.Duration // test-only slow down on writes
    log               *logger.Logger
    MaxMessageBytes   int // hard limit; close with 1009 if exceeded
    SoftWarnBytes     int // warn when value exceeds this size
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
        log: logger.New(),
        MaxMessageBytes: 512 * 1024,
        SoftWarnBytes:   64 * 1024,
    }
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    conn, err := h.upgrader.Upgrade(w, r, nil)
    if err != nil {
        return
    }
    defer conn.Close()
    metrics.WS.Connections.Inc()
    defer metrics.WS.Connections.Dec()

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

    // optional consumer stream to out
    var cons Consumer
    if h.ConsumerF != nil {
        cons = h.ConsumerF()
        // bridge channel to enforce non-blocking forward and backpressure close
        consOut := make(chan Message, h.OutboundQueueSize)
        go func() { _ = cons.Consume(ctx, consOut); close(consOut) }()
        go func() {
            for {
                select {
                case <-ctx.Done():
                    return
                case m, ok := <-consOut:
                    if !ok {
                        return
                    }
                    select {
                    case out <- m:
                        metrics.WS.Forwarded.Inc()
                    default:
                        // outbound buffer full -> backpressure close
                        _ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1008, "backpressure"), time.Now().Add(h.WriteTimeout))
                        metrics.WS.Backpressure.Inc()
                        cancel()
                        return
                    }
                }
            }
        }()
        defer cons.Close()
    }

    // write pump
    errc := make(chan error, 1)
    go func() {
        for {
            select {
            case <-ctx.Done():
                errc <- nil
                return
            case m, ok := <-out:
                if !ok {
                    errc <- nil
                    return
                }
                conn.SetWriteDeadline(time.Now().Add(h.WriteTimeout))
                if h.writeDelay > 0 {
                    time.Sleep(h.writeDelay)
                }
                if err := conn.WriteJSON(m); err != nil {
                    errc <- err
                    return
                }
            }
        }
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
        // enforce size limits
        if n := len([]byte(im.Value)); h.MaxMessageBytes > 0 && n > h.MaxMessageBytes {
            _ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1009, "message_too_big"), time.Now().Add(h.WriteTimeout))
            return
        } else if h.SoftWarnBytes > 0 && n > h.SoftWarnBytes {
            h.log.Warn("ws_value_large", "size", n)
        }
        if im.Key == "" {
            im.Key = uuid.NewString()
        }
        if err := h.Pub.Publish(ctx, []byte(im.Key), []byte(im.Value)); err != nil {
            // produce error; log and increment metrics; do not echo
            h.log.Error("kafka_produce_failed", "err", err.Error())
            metrics.WS.ProduceFailures.Inc()
        }
    }
}

var ErrBackpressure = errors.New("backpressure")

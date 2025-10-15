package websocket

import (
    "context"
    "net/http/httptest"
    "testing"
    "time"

    "github.com/gorilla/websocket"
)

func TestBackpressureClose(t *testing.T) {
    // Create handler with tiny outbound queue and slow writes; feed many consumer messages
    h := New(pubAdapter{}, 1)
    h.ReadTimeout = 2 * time.Second
    h.WriteTimeout = 2 * time.Second
    h.PingPeriod = 500 * time.Millisecond
    h.writeDelay = 50 * time.Millisecond
    // Consumer generates many messages immediately to overflow outbound buffer
    h.ConsumerF = func() Consumer { return &fakeConsumer{msgs: makeBurst(100)} }

    srv := httptest.NewServer(h)
    defer srv.Close()

    u := "ws" + srv.URL[len("http"):]
    c, _, err := websocket.DefaultDialer.Dial(u, nil)
    if err != nil {
        t.Fatalf("dial: %v", err)
    }
    defer c.Close()

    // Expect close 1008 due to backpressure
    deadline := time.Now().Add(3 * time.Second)
    for {
        if time.Now().After(deadline) {
            t.Fatalf("timeout waiting for backpressure close")
        }
        _, _, err = c.ReadMessage()
        if err != nil {
            if ce, ok := err.(*websocket.CloseError); ok && ce.Code == 1008 {
                return
            }
            t.Fatalf("unexpected error: %v", err)
        }
    }
}

// pubAdapter implements Publisher with a no-op publish.
type pubAdapter struct{}

func (pubAdapter) Publish(_ context.Context, key, value []byte) error { return nil }

// --- New tests for Consumer -> WS streaming ---

type fakeConsumer struct{ msgs []Message }

func (f *fakeConsumer) Consume(ctx context.Context, out chan<- Message) error {
    for _, m := range f.msgs {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case out <- m:
        }
    }
    // wait a tick to allow write pump to flush
    select {
    case <-ctx.Done():
    case <-time.After(50 * time.Millisecond):
    }
    return nil
}
func (f *fakeConsumer) Close() error { return nil }

func TestConsumerMessagesForwarded(t *testing.T) {
    msgs := []Message{{Key: "k1", Value: "v1"}, {Key: "k2", Value: "v2"}}
    h := New(pubAdapter{}, 4)
    // Inject consumer factory
    h.ConsumerF = func() Consumer { return &fakeConsumer{msgs: msgs} }
    h.ReadTimeout = 2 * time.Second
    h.WriteTimeout = 2 * time.Second
    srv := httptest.NewServer(h)
    defer srv.Close()

    u := "ws" + srv.URL[len("http"):]
    c, _, err := websocket.DefaultDialer.Dial(u, nil)
    if err != nil {
        t.Fatalf("dial: %v", err)
    }
    defer c.Close()

    // Read two forwarded messages
    got := make([]Message, 0, 2)
    deadline := time.Now().Add(2 * time.Second)
    for len(got) < 2 {
        if time.Now().After(deadline) {
            t.Fatalf("timeout waiting for forwarded messages; got=%v", got)
        }
        var m Message
        if err := c.ReadJSON(&m); err != nil {
            continue
        }
        got = append(got, m)
    }
    if got[0].Value != "v1" || got[1].Value != "v2" {
        t.Fatalf("unexpected values: %+v", got)
    }
}

func makeBurst(n int) []Message {
    out := make([]Message, n)
    for i := 0; i < n; i++ {
        out[i] = Message{Key: "k", Value: "v"}
    }
    return out
}

func TestMessageTooBigCloses(t *testing.T) {
    h := New(pubAdapter{}, 4)
    h.MaxMessageBytes = 1024 // 1KB
    srv := httptest.NewServer(h)
    defer srv.Close()

    u := "ws" + srv.URL[len("http"):]
    c, _, err := websocket.DefaultDialer.Dial(u, nil)
    if err != nil {
        t.Fatalf("dial: %v", err)
    }
    defer c.Close()

    // create a payload > 1KB
    big := make([]byte, 2048)
    for i := range big { big[i] = 'a' }
    msg := map[string]any{"value": string(big)}
    if err := c.WriteJSON(msg); err != nil {
        t.Fatalf("write: %v", err)
    }

    // Expect close 1009
    _, _, err = c.ReadMessage()
    if ce, ok := err.(*websocket.CloseError); !ok || ce.Code != 1009 {
        t.Fatalf("expected 1009 close, got %v", err)
    }
}

// Test that background goroutines (consumer + bridges) exit promptly on close.
func TestGoroutinesExitOnClose(t *testing.T) {
    done := make(chan struct{})
    // consumer that waits on ctx.Done
    type blockingConsumer struct{}
    (blockingConsumer) Close() error { return nil }
    func (blockingConsumer) Consume(ctx context.Context, out chan<- Message) error {
        <-ctx.Done()
        close(done)
        return nil
    }

    h := New(pubAdapter{}, 2)
    h.ReadTimeout = 1 * time.Second
    h.WriteTimeout = 1 * time.Second
    h.PingPeriod = 200 * time.Millisecond
    h.ConsumerF = func() Consumer { return blockingConsumer{} }

    srv := httptest.NewServer(h)
    defer srv.Close()

    u := "ws" + srv.URL[len("http"):]
    c, _, err := websocket.DefaultDialer.Dial(u, nil)
    if err != nil {
        t.Fatalf("dial: %v", err)
    }
    // Close client to trigger server read error and context cancel
    _ = c.Close()

    select {
    case <-done:
        // ok
    case <-time.After(2 * time.Second):
        t.Fatalf("consumer did not exit after connection close")
    }
}

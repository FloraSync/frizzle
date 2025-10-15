//go:build integration

package itest

import (
    "context"
    "crypto/rand"
    "encoding/base64"
    "encoding/json"
    "io"
    "net/http"
    "net/url"
    "testing"
    "time"

    kafka "github.com/segmentio/kafka-go"
    "github.com/gorilla/websocket"
    "strings"
)

func Test_WSToKafkaRoundTrip(t *testing.T) {
    // 1) Wait for app readiness (JWKS warm + Kafka connectivity)
    waitReady(t, "http://localhost:8800/readyz", 90*time.Second)

    // 2) Get an access token from Keycloak using ROPC against imported realm
    token := getToken(t,
        "http://localhost:8080/realms/frizzle/protocol/openid-connect/token",
        "frizzle-app",
        "frizzle-app-secret",
        "employee-user",
        "employee123",
    )

    // 3) Prepare a Kafka reader positioned at the end so we read only new messages
    r := kafka.NewReader(kafka.ReaderConfig{
        Brokers:     []string{"localhost:29092"},
        Topic:       "frizzle",
        StartOffset: kafka.LastOffset,
        MinBytes:    1,
        MaxBytes:    10e6,
    })
    defer r.Close()

    // 4) Connect to the WebSocket with Authorization header
    dialer := websocket.Dialer{}
    hdr := http.Header{}
    hdr.Set("Authorization", "Bearer "+token)
    ws, resp, err := dialer.Dial("ws://localhost:8800/ws", hdr)
    if err != nil {
        status := 0
        var body string
        if resp != nil {
            status = resp.StatusCode
            b, _ := io.ReadAll(resp.Body)
            resp.Body.Close()
            body = string(b)
        }
        t.Fatalf("websocket dial: %v (status=%d body=%q)", err, status, body)
    }
    defer ws.Close()

    // 5) Send a unique message value; key left empty to allow server to assign UUID
    val := randomPayload(t)
    send := map[string]string{"value": val}
    if err := ws.WriteJSON(send); err != nil {
        t.Fatalf("ws write: %v", err)
    }

    // Read until we receive the forwarded Kafka record over WS (has topic/offset)
    type wsMsg struct{ Topic string; Partition int; Offset int64; Key, Value string }
    found := false
    deadline := time.Now().Add(30 * time.Second)
    for !found && time.Now().Before(deadline) {
        var m wsMsg
        if err := ws.ReadJSON(&m); err != nil {
            continue
        }
        if m.Value == val && (m.Topic != "" || m.Offset != 0) {
            found = true
            break
        }
    }
    if !found {
        t.Fatalf("did not receive forwarded WS record in time")
    }

    // 6) Read next Kafka record and verify value
    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()
    msg, err := r.ReadMessage(ctx)
    if err != nil {
        t.Fatalf("kafka read: %v", err)
    }
    if string(msg.Value) != val {
        t.Fatalf("kafka value mismatch: got %q want %q", string(msg.Value), val)
    }
}

func waitReady(t *testing.T, url string, timeout time.Duration) {
    t.Helper()
    deadline := time.Now().Add(timeout)
    client := &http.Client{Timeout: 2 * time.Second}
    for time.Now().Before(deadline) {
        resp, err := client.Get(url)
        if err == nil && resp.StatusCode == 200 {
            io.Copy(io.Discard, resp.Body)
            resp.Body.Close()
            return
        }
        if resp != nil {
            io.Copy(io.Discard, resp.Body)
            resp.Body.Close()
        }
        time.Sleep(2 * time.Second)
    }
    t.Fatalf("service not ready within %s", timeout)
}

func getToken(t *testing.T, tokenURL, clientID, clientSecret, username, password string) string {
    t.Helper()
    data := url.Values{}
    data.Set("grant_type", "password")
    data.Set("client_id", clientID)
    data.Set("client_secret", clientSecret)
    data.Set("username", username)
    data.Set("password", password)
    req, _ := http.NewRequest(http.MethodPost, tokenURL, strings.NewReader(data.Encode()))
    req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
    client := &http.Client{Timeout: 5 * time.Second}
    resp, err := client.Do(req)
    if err != nil {
        t.Fatalf("token request: %v", err)
    }
    defer resp.Body.Close()
    if resp.StatusCode != 200 {
        b, _ := io.ReadAll(resp.Body)
        t.Fatalf("token http %d: %s", resp.StatusCode, string(b))
    }
    var out struct {
        AccessToken string `json:"access_token"`
    }
    if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
        t.Fatalf("decode token: %v", err)
    }
    if out.AccessToken == "" {
        t.Fatalf("empty access token")
    }
    return out.AccessToken
}

func randomPayload(t *testing.T) string {
    t.Helper()
    var b [16]byte
    if _, err := rand.Read(b[:]); err != nil {
        t.Fatalf("rand: %v", err)
    }
    return base64.RawURLEncoding.EncodeToString(b[:])
}

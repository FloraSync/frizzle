package auth

import (
    "context"
    "crypto/rand"
    "crypto/rsa"
    "encoding/base64"
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "sync"
    "sync/atomic"
    "testing"
    "time"
)

// jwk represents a single RSA JWK (minimal fields we care about).
type jwk struct {
    Kty string `json:"kty"`
    Kid string `json:"kid"`
    Use string `json:"use,omitempty"`
    Alg string `json:"alg,omitempty"`
    N   string `json:"n"`
    E   string `json:"e"`
}

type jwksDoc struct {
    Keys []jwk `json:"keys"`
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func rsaToJWK(kid string, pub *rsa.PublicKey) jwk {
    n := pub.N.Bytes()
    e := uint64(pub.E)
    eb := []byte{byte(e >> 24), byte(e >> 16), byte(e >> 8), byte(e)}
    // trim leading zeros for exponent encoding per JWK base64url
    i := 0
    for i < len(eb)-1 && eb[i] == 0 {
        i++
    }
    eb = eb[i:]
    return jwk{Kty: "RSA", Kid: kid, Use: "sig", Alg: "RS256", N: b64url(n), E: b64url(eb)}
}

// TestJWKS_WarmupAndLookup ensures cache warmup marks ready and returns the key.
func TestJWKS_WarmupAndLookup(t *testing.T) {
    t.Parallel()

    priv, err := rsa.GenerateKey(rand.Reader, 1024)
    if err != nil { t.Fatalf("gen rsa: %v", err) }
    pub := &priv.PublicKey

    var fetches int64
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        atomic.AddInt64(&fetches, 1)
        w.Header().Set("Content-Type", "application/json")
        _ = json.NewEncoder(w).Encode(jwksDoc{Keys: []jwk{rsaToJWK("kid1", pub)}})
    }))
    defer srv.Close()

    cache := NewJWKSCache(context.Background(), srv.URL, &http.Client{Timeout: 2 * time.Second}, 50*time.Millisecond, 5*time.Second)
    defer cache.Close()

    if !cache.Ready(context.Background()) { t.Fatalf("expected ready after warmup") }
    if _, err := cache.GetPublicKey(context.Background(), "kid1"); err != nil { t.Fatalf("get: %v", err) }
    if atomic.LoadInt64(&fetches) < 1 { t.Fatalf("expected at least one fetch, got %d", fetches) }
}

// TestJWKS_Rotation ensures refresh picks up new keys.
func TestJWKS_Rotation(t *testing.T) {
    t.Parallel()

    priv1, _ := rsa.GenerateKey(rand.Reader, 1024)
    priv2, _ := rsa.GenerateKey(rand.Reader, 1024)
    pub1 := &priv1.PublicKey
    pub2 := &priv2.PublicKey

    var current int32 = 1
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        if atomic.LoadInt32(&current) == 1 {
            _ = json.NewEncoder(w).Encode(jwksDoc{Keys: []jwk{rsaToJWK("kid1", pub1)}})
            return
        }
        _ = json.NewEncoder(w).Encode(jwksDoc{Keys: []jwk{rsaToJWK("kid2", pub2)}})
    }))
    defer srv.Close()

    cache := NewJWKSCache(context.Background(), srv.URL, &http.Client{Timeout: 2 * time.Second}, 25*time.Millisecond, 5*time.Second)
    defer cache.Close()
    if !cache.Ready(context.Background()) { t.Fatalf("expected ready after warmup") }

    // swap to new JWKS keys
    atomic.StoreInt32(&current, 2)
    time.Sleep(60 * time.Millisecond) // allow at least 2 refresh ticks

    if _, err := cache.GetPublicKey(context.Background(), "kid2"); err != nil { t.Fatalf("get kid2: %v", err) }
}

// TestJWKS_OnDemandFetchDedup ensures a missed kid triggers at most one fetch for many callers.
func TestJWKS_OnDemandFetchDedup(t *testing.T) {
    t.Parallel()

    priv, _ := rsa.GenerateKey(rand.Reader, 1024)
    pub := &priv.PublicKey

    var fetches int64
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        atomic.AddInt64(&fetches, 1)
        w.Header().Set("Content-Type", "application/json")
        _ = json.NewEncoder(w).Encode(jwksDoc{Keys: []jwk{rsaToJWK("newkid", pub)}})
    }))
    defer srv.Close()

    cache := NewJWKSCache(context.Background(), srv.URL, &http.Client{Timeout: 2 * time.Second}, 1*time.Hour, 5*time.Second)
    defer cache.Close()

    // Start with on-demand: request kid not present until fetch
    const N = 20
    var wg sync.WaitGroup
    wg.Add(N)
    errs := make(chan error, N)
    for i := 0; i < N; i++ {
        go func() {
            defer wg.Done()
            _, err := cache.GetPublicKey(context.Background(), "newkid")
            errs <- err
        }()
    }
    wg.Wait()
    close(errs)
    for err := range errs {
        if err != nil { t.Fatalf("unexpected err: %v", err) }
    }
    if atomic.LoadInt64(&fetches) != 1 {
        t.Fatalf("expected exactly one fetch, got %d", fetches)
    }
}

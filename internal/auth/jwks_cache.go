package auth

import (
    "context"
    "crypto/rsa"
    "encoding/base64"
    "encoding/json"
    "errors"
    "math/big"
    "net/http"
    "sync"
    "time"
)

import (
    "github.com/FloraSync/frizzle/v2/pkg/logger"
    "github.com/FloraSync/frizzle/v2/pkg/metrics"
)

// JWKSCache implements KeyStore backed by a remote JWKS endpoint with caching.
type JWKSCache struct {
    mu sync.RWMutex
    // kid -> public key
    keys map[string]any

    url    string
    client *http.Client

    refreshInterval time.Duration
    cacheTTL        time.Duration

    lastFetch   time.Time
    lastSuccess time.Time

    // single-flight fetch guard
    fetchMu sync.Mutex

    closed chan struct{}
    wg     sync.WaitGroup

    log *logger.Logger
}

// NewJWKSCache constructs a JWKS cache, performs an initial synchronous fetch, and
// starts a background refresher.
func NewJWKSCache(ctx context.Context, url string, httpClient *http.Client, refreshInterval, cacheTTL time.Duration) *JWKSCache {
    if httpClient == nil {
        httpClient = &http.Client{Timeout: 5 * time.Second}
    }
    c := &JWKSCache{
        keys:            make(map[string]any),
        url:             url,
        client:          httpClient,
        refreshInterval: refreshInterval,
        cacheTTL:        cacheTTL,
        closed:          make(chan struct{}),
        log:             logger.New(),
    }

    // Initial warmup fetch (fail closed if unavailable; callers can check Ready).
    metrics.JWKS.RefreshTotal.Inc()
    start := time.Now()
    if err := c.fetch(ctx); err != nil {
        c.log.Error("jwks_warmup_failed", "err", err.Error())
    } else {
        c.mu.RLock()
        n := len(c.keys)
        c.mu.RUnlock()
        metrics.JWKS.RefreshSuccess.Inc()
        metrics.JWKS.KeysCurrent.Set(float64(n))
        c.log.Info("jwks_warmup_success", "keys", n, "latency_ms", time.Since(start).Milliseconds())
    }

    // Background refresh loop.
    if refreshInterval > 0 {
        c.wg.Add(1)
        go func() {
            defer c.wg.Done()
            ticker := time.NewTicker(refreshInterval)
            defer ticker.Stop()
            for {
                select {
                case <-ticker.C:
                    metrics.JWKS.RefreshTotal.Inc()
                    st := time.Now()
                    if err := c.fetch(context.Background()); err != nil {
                        metrics.JWKS.RefreshFailure.Inc()
                        c.log.Error("jwks_refresh_failed", "err", err.Error())
                    } else {
                        c.mu.RLock()
                        n := len(c.keys)
                        c.mu.RUnlock()
                        metrics.JWKS.RefreshSuccess.Inc()
                        metrics.JWKS.KeysCurrent.Set(float64(n))
                        c.log.Info("jwks_refresh_success", "keys", n, "latency_ms", time.Since(st).Milliseconds())
                    }
                case <-c.closed:
                    return
                }
            }
        }()
    }
    return c
}

// Close stops the background refresher and waits for shutdown.
func (c *JWKSCache) Close() {
    close(c.closed)
    c.wg.Wait()
}

// Ready reports whether the cache has at least one key and the last successful
// refresh was within the configured TTL.
func (c *JWKSCache) Ready(ctx context.Context) bool {
    c.mu.RLock()
    defer c.mu.RUnlock()
    if len(c.keys) == 0 {
        return false
    }
    if c.cacheTTL <= 0 {
        return true
    }
    return time.Since(c.lastSuccess) <= c.cacheTTL
}

// GetPublicKey returns the public key for the given kid. If missing, it performs
// a single on-demand fetch (deduped across callers) and retries once.
func (c *JWKSCache) GetPublicKey(ctx context.Context, kid string) (any, error) {
    // Fast path: try current cache.
    c.mu.RLock()
    k, ok := c.keys[kid]
    c.mu.RUnlock()
    if ok {
        return k, nil
    }

    // Miss: attempt a single-flight fetch if we haven't just fetched.
    c.maybeFetch(ctx)

    // Retry lookup once.
    c.mu.RLock()
    k, ok = c.keys[kid]
    c.mu.RUnlock()
    if ok {
        return k, nil
    }
    return nil, errors.New("unknown kid")
}

// maybeFetch performs a deduplicated fetch with a small cooldown to avoid
// hammering the endpoint.
func (c *JWKSCache) maybeFetch(ctx context.Context) {
    c.fetchMu.Lock()
    defer c.fetchMu.Unlock()
    if time.Since(c.lastFetch) < 500*time.Millisecond {
        return
    }
    metrics.JWKS.OnDemandFetch.Inc()
    st := time.Now()
    if err := c.fetch(ctx); err != nil {
        c.log.Warn("jwks_ondemand_failed", "err", err.Error())
    } else {
        c.mu.RLock()
        n := len(c.keys)
        c.mu.RUnlock()
        c.log.Info("jwks_ondemand_success", "keys", n, "latency_ms", time.Since(st).Milliseconds())
    }
}

// fetch retrieves and parses JWKS, swapping the key map on success.
func (c *JWKSCache) fetch(ctx context.Context) error {
    req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
    if err != nil {
        return err
    }
    resp, err := c.client.Do(req)
    c.mu.Lock()
    c.lastFetch = time.Now()
    c.mu.Unlock()
    if err != nil {
        return err
    }
    defer resp.Body.Close()
    if resp.StatusCode != http.StatusOK {
        return errors.New("jwks: non-200 response")
    }

    var doc struct {
        Keys []struct {
            Kty string `json:"kty"`
            Kid string `json:"kid"`
            Alg string `json:"alg"`
            N   string `json:"n"`
            E   string `json:"e"`
        } `json:"keys"`
    }
    if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
        return err
    }

    newMap := make(map[string]any)
    for _, j := range doc.Keys {
        if j.Kty != "RSA" || j.Kid == "" || j.N == "" || j.E == "" {
            continue
        }
        nb, err := base64.RawURLEncoding.DecodeString(j.N)
        if err != nil || len(nb) == 0 {
            continue
        }
        eb, err := base64.RawURLEncoding.DecodeString(j.E)
        if err != nil || len(eb) == 0 {
            continue
        }
        // big-endian bytes to int
        e := 0
        for _, b := range eb {
            e = (e << 8) | int(b)
        }
        if e <= 0 {
            continue
        }
        pk := &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
        newMap[j.Kid] = pk
    }

    if len(newMap) == 0 {
        // Don't swap to empty; retain last-good keys.
        return errors.New("jwks: no usable keys")
    }

    c.mu.Lock()
    c.keys = newMap
    c.lastSuccess = time.Now()
    c.mu.Unlock()
    return nil
}

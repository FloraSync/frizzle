package metrics

// Minimal no-op metrics facade to allow instrumentation without dependency
// on a metrics library. Can be wired to Prometheus later.

type Counter interface {
    Inc()
    Add(float64)
}

type Gauge interface {
    Set(float64)
    Inc()
    Dec()
}

type noopCounter struct{}

func (noopCounter) Inc()            {}
func (noopCounter) Add(float64)     {}

type noopGauge struct{}

func (noopGauge) Set(float64) {}
func (noopGauge) Inc()        {}
func (noopGauge) Dec()        {}

// JWKS exposes counters/gauges for the JWKS cache behavior.
var JWKS = struct {
    RefreshTotal   Counter
    RefreshSuccess Counter
    RefreshFailure Counter
    OnDemandFetch  Counter
    KeysCurrent    Gauge
}{
    RefreshTotal:   noopCounter{},
    RefreshSuccess: noopCounter{},
    RefreshFailure: noopCounter{},
    OnDemandFetch:  noopCounter{},
    KeysCurrent:    noopGauge{},
}

// WS exposes counters for websocket behavior.
var WS = struct {
    Backpressure    Counter
    ProduceFailures Counter
    Forwarded       Counter
    Connections     Gauge
}{
    Backpressure:    noopCounter{},
    ProduceFailures: noopCounter{},
    Forwarded:       noopCounter{},
    Connections:     noopGauge{},
}

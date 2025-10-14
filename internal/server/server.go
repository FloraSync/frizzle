package server

import (
	"encoding/json"
	"net/http"
)

type Readiness interface {
	Ready() bool
}

type HTTPServer struct {
	mux *http.ServeMux
}

func NewHTTPServer() *HTTPServer { return &HTTPServer{mux: http.NewServeMux()} }

func (s *HTTPServer) Handle(pattern string, h http.Handler) { s.mux.Handle(pattern, h) }

func (s *HTTPServer) Handler() http.Handler { return s.mux }

func HealthzHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
}

func ReadyzHandler(authReady func() bool, kafkaReady func() bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ready := true
		if authReady != nil {
			ready = ready && authReady()
		}
		if kafkaReady != nil {
			ready = ready && kafkaReady()
		}
		if !ready {
			http.Error(w, `{"error":"not ready"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})
}

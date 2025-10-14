package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthz(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/healthz", nil)
	HealthzHandler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestReadyz_NotReady(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/readyz", nil)
	ReadyzHandler(func() bool { return false }, func() bool { return true }).ServeHTTP(rr, req)
	if rr.Code == http.StatusOK {
		t.Fatalf("expected non-200 when not ready")
	}
}

func TestReadyz_Ready(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/readyz", nil)
	ReadyzHandler(func() bool { return true }, func() bool { return true }).ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

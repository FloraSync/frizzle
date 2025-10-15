package logger

import (
    "testing"

    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
    "go.uber.org/zap/zaptest/observer"
)

func TestLogger_InfoWithFields(t *testing.T) {
    core, obs := observer.New(zapcore.InfoLevel)
    zl := zap.New(core).Sugar()
    l := NewWithZap(zl)

    l.Info("hello", "request_id", "abc", "n", 1)

    logs := obs.All()
    if len(logs) != 1 {
        t.Fatalf("expected 1 log, got %d", len(logs))
    }
    if logs[0].Message != "hello" {
        t.Fatalf("unexpected message: %s", logs[0].Message)
    }
    // Fields from SugaredLogger are stored as zap fields in the entry context
    ctx := logs[0].Context
    foundReq := false
    foundN := false
    for _, f := range ctx {
        if f.Key == "request_id" && f.String == "abc" {
            foundReq = true
        }
        if f.Key == "n" && f.Integer == 1 {
            foundN = true
        }
    }
    if !foundReq || !foundN {
        t.Fatalf("missing expected fields: request_id=%v n=%v", foundReq, foundN)
    }
}


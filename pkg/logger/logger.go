package logger

import (
    "go.uber.org/zap"
    "go.uber.org/zap/zapcore"
    "time"
)

// Logger is a thin wrapper over zap's SugaredLogger to keep call sites simple
// and decouple the rest of the codebase from zap specifics.
type Logger struct {
    z *zap.SugaredLogger
}

// New returns a production JSON logger writing to stdout with RFC3339Nano timestamps
// and keys: ts, level, msg.
func New() *Logger {
    cfg := zap.NewProductionConfig()
    cfg.Encoding = "json"
    cfg.EncoderConfig = zapcore.EncoderConfig{
        TimeKey:        "ts",
        LevelKey:       "level",
        NameKey:        "logger",
        CallerKey:      "caller",
        MessageKey:     "msg",
        StacktraceKey:  "stack",
        LineEnding:     zapcore.DefaultLineEnding,
        EncodeLevel:    zapcore.LowercaseLevelEncoder,
        EncodeTime:     rfc3339NanoTimeEncoder,
        EncodeDuration: zapcore.MillisDurationEncoder,
        EncodeCaller:   zapcore.ShortCallerEncoder,
    }
    l, err := cfg.Build()
    if err != nil {
        // fallback to a no-op logger on construction failure
        return &Logger{z: zap.NewNop().Sugar()}
    }
    return &Logger{z: l.Sugar()}
}

// NewNop returns a disabled logger which does nothing.
func NewNop() *Logger { return &Logger{z: zap.NewNop().Sugar()} }

// NewWithZap allows constructing from an existing zap SugaredLogger (primarily for tests).
func NewWithZap(s *zap.SugaredLogger) *Logger { return &Logger{z: s} }

func (l *Logger) Info(msg string, kv ...any)  { l.z.Infow(msg, kv...) }
func (l *Logger) Error(msg string, kv ...any) { l.z.Errorw(msg, kv...) }
func (l *Logger) Warn(msg string, kv ...any)  { l.z.Warnw(msg, kv...) }
func (l *Logger) Debug(msg string, kv ...any) { l.z.Debugw(msg, kv...) }
func (l *Logger) With(kv ...any) *Logger     { return &Logger{z: l.z.With(kv...)} }
func (l *Logger) Sync() error                 { return l.z.Sync() }

func rfc3339NanoTimeEncoder(t time.Time, enc zapcore.PrimitiveArrayEncoder) {
    enc.AppendString(t.UTC().Format(time.RFC3339Nano))
}

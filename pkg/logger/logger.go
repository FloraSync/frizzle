package logger

import (
	"log"
	"os"
)

// Logger is a minimal facade around the standard log package for now.
// This is a placeholder to be replaced with structured logging (zap/slog).
type Logger struct {
	l *log.Logger
}

func New() *Logger {
	return &Logger{l: log.New(os.Stdout, "", log.LstdFlags)}
}

func (l *Logger) Info(msg string)  { l.l.Println("INFO:", msg) }
func (l *Logger) Error(msg string) { l.l.Println("ERROR:", msg) }

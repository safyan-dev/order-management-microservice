// Package logger configures the shared structured logger (log/slog) used by
// every service. Logs go to stdout as single-line JSON so they can be read
// directly from `docker compose logs` or shipped to a log aggregator later.
package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New returns the process-wide default logger. level is "debug", "info" or
// "error"; anything else falls back to info.
func New(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: lv,
	})
	return slog.New(handler)
}

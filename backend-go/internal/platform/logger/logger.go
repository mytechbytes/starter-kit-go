// Package logger makes the application's structured logger.
package logger

import (
	"io"
	"log/slog"
)

// New writes JSON lines at the given level and above.
func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}

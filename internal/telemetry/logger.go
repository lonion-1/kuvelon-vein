package telemetry

import (
	"io"
	"log/slog"
)

// NewLogger returns a JSON structured logger writing to w (stderr in the
// CLI). A nil w discards output. Callers must log aggregate counts only:
// never URLs, hosts, headers, or bodies.
func NewLogger(w io.Writer) *slog.Logger {
	if w == nil {
		w = io.Discard
	}
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
}

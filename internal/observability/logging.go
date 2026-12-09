package observability

import (
	"io"
	"log/slog"
	"strings"
)

// NewLogger builds the structured JSON logger used by the API and worker.
// Unknown level names fall back to info.
func NewLogger(output io.Writer, levelName string) *slog.Logger {
	var level slog.Level

	switch strings.ToLower(strings.TrimSpace(levelName)) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{
		Level: level,
	}))
}

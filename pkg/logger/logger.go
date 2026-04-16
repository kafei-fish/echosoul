package logger

import (
	"io"
	"log/slog"
	"os"
)

// New creates a JSON-formatted slog.Logger that writes to w.
// Valid level strings: "debug", "info", "warn", "error". Unknown values default to "info".
// Pass os.Stdout (or a bytes.Buffer in tests) as w.
func New(level string, w ...io.Writer) *slog.Logger {
	out := io.Writer(os.Stdout)
	if len(w) > 0 && w[0] != nil {
		out = w[0]
	}
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{
		Level: parseLevel(level),
	}))
}

func parseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

package jobs

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRiverLoggerDropsInfoAndKeepsWarn(t *testing.T) {
	var buf bytes.Buffer
	base := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo}))
	filtered := riverLogger(base)
	filtered.Info("producer: Producer job counts")
	filtered.With("component", "producer").Warn("queue is behind")
	text := buf.String()
	if strings.Contains(text, "Producer job counts") {
		t.Fatalf("info was written: %s", text)
	}
	if !strings.Contains(text, "queue is behind") {
		t.Fatalf("warn was dropped: %s", text)
	}
}

func TestRiverLoggerKeepsInfoWhenDebugIsEnabled(t *testing.T) {
	var buf bytes.Buffer
	base := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	riverLogger(base).Info("River client started")
	if !strings.Contains(buf.String(), "River client started") {
		t.Fatalf("debug mode dropped info: %s", buf.String())
	}
}

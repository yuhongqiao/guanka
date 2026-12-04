package mcp

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"guanka/internal/app"
	"guanka/internal/domain"
)

type logCapture struct {
	records []slog.Record
}

func (h *logCapture) Enabled(context.Context, slog.Level) bool { return true }

func (h *logCapture) Handle(_ context.Context, record slog.Record) error {
	h.records = append(h.records, record.Clone())
	return nil
}

func (h *logCapture) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *logCapture) WithGroup(string) slog.Handler { return h }

func TestToolRefusalsLogAtInfoAndInternalErrorsAtError(t *testing.T) {
	capture := &logCapture{}
	previous := slog.Default()
	slog.SetDefault(slog.New(capture))
	t.Cleanup(func() { slog.SetDefault(previous) })

	req := &sdkmcp.CallToolRequest{Params: &sdkmcp.CallToolParamsRaw{Name: "create_task"}}
	who := caller{project: "shop"}
	got := done(context.Background(), req, who, &app.ValidationError{Fields: []app.FieldError{{
		Location: "phase", Message: "建一条时必填",
	}}})
	if got == nil || got.Error() == "" {
		t.Fatal("validation error was dropped")
	}
	if len(capture.records) != 1 || capture.records[0].Level != slog.LevelInfo {
		t.Fatalf("validation log %#v", levels(capture.records))
	}
	info := attrs(capture.records[0])
	if info["tool"] != "create_task" || info["project"] != "shop" || info["error"] == "" || info["cause"] != "" {
		t.Fatalf("validation attrs %#v", info)
	}
	if !strings.Contains(info["error"], "VALIDATION_FAILED") || !strings.Contains(info["error"], "建一条时必填") {
		t.Fatalf("validation text %q", info["error"])
	}

	capture.records = nil
	refused := done(context.Background(), req, who, &domain.Violation{Code: domain.CodeForbidden, Message: "an AI cannot do this"})
	if refused == nil || len(capture.records) != 1 || capture.records[0].Level != slog.LevelInfo {
		t.Fatalf("rule log %v %#v", refused, levels(capture.records))
	}

	capture.records = nil
	cause := errors.New("disk offline")
	internal := done(context.Background(), req, who, cause)
	if internal == nil || len(capture.records) != 1 || capture.records[0].Level != slog.LevelError {
		t.Fatalf("internal log %v %#v", internal, levels(capture.records))
	}
	logged := attrs(capture.records[0])
	if logged["tool"] != "create_task" || logged["project"] != "shop" || !strings.Contains(logged["error"], "INTERNAL") || !strings.Contains(logged["cause"], "disk offline") {
		t.Fatalf("internal attrs %#v", logged)
	}
}

func levels(records []slog.Record) []slog.Level {
	out := make([]slog.Level, len(records))
	for i, record := range records {
		out[i] = record.Level
	}
	return out
}

func attrs(record slog.Record) map[string]string {
	out := map[string]string{}
	record.Attrs(func(attr slog.Attr) bool {
		out[attr.Key] = attr.Value.String()
		return true
	})
	return out
}

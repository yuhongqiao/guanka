package main

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// lockedBuf is safe to read while the server goroutine writes logs.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestCommands(t *testing.T) {
	started := 0
	start := func() error {
		started++
		return nil
	}

	t.Run("no args starts the server", func(t *testing.T) {
		started = 0
		if code := run(nil, ioDiscard(), ioDiscard(), start); code != 0 || started != 1 {
			t.Fatalf("code %d, started %d", code, started)
		}
	})
	t.Run("serve starts the server", func(t *testing.T) {
		started = 0
		if code := run([]string{"serve"}, ioDiscard(), ioDiscard(), start); code != 0 || started != 1 {
			t.Fatalf("code %d, started %d", code, started)
		}
	})
	for _, arg := range []string{"help", "-h", "--help"} {
		t.Run(arg, func(t *testing.T) {
			started = 0
			var stdout, stderr bytes.Buffer
			code := run([]string{arg}, &stdout, &stderr, start)
			if code != 0 || started != 0 {
				t.Fatalf("code %d, started %d", code, started)
			}
			if !strings.Contains(stdout.String(), "Usage:") || stderr.Len() != 0 {
				t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
			}
		})
	}
	t.Run("openapi prints the description and does not start", func(t *testing.T) {
		started = 0
		var stdout, stderr bytes.Buffer
		code := run([]string{"openapi"}, &stdout, &stderr, start)
		if code != 0 || started != 0 {
			t.Fatalf("code %d, started %d, stderr %s", code, started, stderr.String())
		}
		if !strings.Contains(stdout.String(), "openapi:") || !strings.Contains(stdout.String(), "Guanka API") {
			t.Fatalf("stdout does not look like the API description:\n%s", stdout.String())
		}
	})
	t.Run("unknown arguments print usage on stderr", func(t *testing.T) {
		started = 0
		var stdout, stderr bytes.Buffer
		code := run([]string{"version"}, &stdout, &stderr, start)
		if code != 2 || started != 0 {
			t.Fatalf("code %d, started %d", code, started)
		}
		if stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
		}
	})
	t.Run("extra arguments are not help", func(t *testing.T) {
		started = 0
		var stdout, stderr bytes.Buffer
		code := run([]string{"help", "more"}, &stdout, &stderr, start)
		if code != 2 || started != 0 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "Usage:") {
			t.Fatalf("code %d stdout %q stderr %q started %d", code, stdout.String(), stderr.String(), started)
		}
	})
}

func TestServerTimeouts(t *testing.T) {
	srv := newHTTPServer("127.0.0.1:0", http.NewServeMux())
	if srv.IdleTimeout != time.Minute {
		t.Fatalf("IdleTimeout = %s", srv.IdleTimeout)
	}
	if srv.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %s, want it unset", srv.WriteTimeout)
	}
}

func TestListeningIsLoggedOnlyAfterListen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	srv := newHTTPServer(taken.Addr().String(), http.NewServeMux())
	if err := serveHTTP(context.Background(), srv, nil, logger); err == nil {
		t.Fatal("listen succeeded on a taken port")
	}
	if strings.Contains(buf.String(), "listening") {
		t.Fatalf("logged listening before listen failed: %s", buf.String())
	}
}

func TestListeningThenShutdown(t *testing.T) {
	var buf lockedBuf
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	srv := newHTTPServer("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveHTTP(ctx, srv, nil, logger) }()

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(buf.String(), "listening") {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for listening: %s", buf.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSecondSignalForcesExit(t *testing.T) {
	signals := make(chan os.Signal, 2)
	stopped := make(chan struct{})
	exited := make(chan int, 1)
	go watchSignals(signals, func() { close(stopped) }, func(code int) { exited <- code })

	signals <- syscall.SIGINT
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("first signal did not call stop")
	}
	select {
	case code := <-exited:
		t.Fatalf("exited after the first signal: %d", code)
	default:
	}

	signals <- syscall.SIGINT
	select {
	case code := <-exited:
		if code != 1 {
			t.Fatalf("exit code %d", code)
		}
	case <-time.After(time.Second):
		t.Fatal("second signal did not exit")
	}
}

func ioDiscard() *bytes.Buffer { return &bytes.Buffer{} }

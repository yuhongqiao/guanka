// Command guanka runs the Guanka server.
//
// Usage:
//
//	guanka           start the server; settings come from environment variables
//	guanka openapi   print the OpenAPI description (YAML) the web app's types are made from
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"guanka/internal/config"
	"guanka/internal/httpapi"
	"guanka/internal/store"
)

func main() {
	var err error
	if len(os.Args) > 1 && os.Args[1] == "openapi" {
		err = printOpenAPI()
	} else {
		err = serve()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "guanka:", err)
		os.Exit(1)
	}
}

func printOpenAPI() error {
	spec, err := httpapi.OpenAPI().YAML()
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(spec)
	return err
}

func serve() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The pool stays open until the process exits. Handlers start using it when the
	// next database-backed tasks land; the startup path already has to connect.
	pool, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.Migrate(ctx, pool); err != nil {
		return err
	}
	logger.Info("database ready")

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:           httpapi.New(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}

	failed := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr)
		failed <- srv.ListenAndServe()
	}()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

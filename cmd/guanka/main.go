// Command guanka runs the Guanka server.
//
// Usage:
//
//	guanka [serve]   start the server; settings come from environment variables
//	guanka openapi   print the OpenAPI description (YAML) the web app's types are made from
//	guanka help      print this help
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"guanka/internal/app"
	"guanka/internal/config"
	"guanka/internal/httpapi"
	"guanka/internal/jobs"
	"guanka/internal/secret"
	"guanka/internal/store"
)

const usage = `Usage:
  guanka [serve]    start the server; settings come from environment variables
  guanka openapi    print the OpenAPI description
  guanka help       show this help

  -h, --help        show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, serve))
}

// run dispatches one command. start is serve in production and a stub in tests,
// so help, openapi, and unknown arguments never open a database.
func run(args []string, stdout, stderr io.Writer, start func() error) int {
	cmd, ok := command(args)
	if !ok {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch cmd {
	case "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "openapi":
		if err := printOpenAPI(stdout); err != nil {
			fmt.Fprintln(stderr, "guanka:", err)
			return 1
		}
		return 0
	default:
		if err := start(); err != nil {
			fmt.Fprintln(stderr, "guanka:", err)
			return 1
		}
		return 0
	}
}

func command(args []string) (string, bool) {
	if len(args) == 0 {
		return "serve", true
	}
	if len(args) != 1 {
		return "", false
	}
	switch args[0] {
	case "serve":
		return "serve", true
	case "openapi":
		return "openapi", true
	case "help", "-h", "--help":
		return "help", true
	default:
		return "", false
	}
}

func printOpenAPI(w io.Writer) error {
	spec, err := httpapi.OpenAPI().YAML()
	if err != nil {
		return err
	}
	_, err = w.Write(spec)
	return err
}

func serve() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go watchSignals(signals, stop, os.Exit)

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

	box, err := secret.New(cfg.AppSecret)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return err
	}
	svc := app.New(pool)
	jobClient, err := jobs.Start(ctx, pool, logger, svc.RecordBurndown, svc.SyncAllRepos)
	if err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := jobClient.Stop(stopCtx); err != nil {
			logger.Error("jobs stop", "err", err)
		}
	}()

	svc.SetBox(box)
	svc.SetFiles(cfg.DataDir, int64(cfg.MaxUploadMB)<<20)
	svc.SetPublicURL(cfg.PublicURL)
	svc.SetPrototype(cfg.PrototypeURL, cfg.AppSecret)
	svc.SetSignupFromEnv(cfg.AllowSignup)
	issued, err := svc.BootstrapAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword)
	if err != nil {
		return err
	}
	if issued.Password != "" {
		logger.Warn("首个管理员已创建。请用下面的邮箱和密码登录，然后马上修改。这行只出现一次。",
			"email", issued.Email, "password", issued.Password)
	}

	srv := newHTTPServer(net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), httpapi.New(httpapi.Deps{
		Service: svc, Config: cfg, Logger: logger, Shutdown: ctx.Done(),
	}))
	var prototype *http.Server
	if cfg.PrototypeURL != "" {
		parsed, err := url.Parse(cfg.PrototypeURL)
		if err != nil {
			return err
		}
		addr := parsed.Host
		if cfg.PrototypeListen != "" {
			addr = cfg.PrototypeListen
		}
		prototype = newHTTPServer(addr, httpapi.PrototypeHandler(svc, cfg.PublicURL, cfg.PrototypeURL, cfg.AppSecret))
	}
	return serveHTTP(ctx, srv, prototype, logger)
}

// newHTTPServer leaves WriteTimeout unset. MCP keeps a response stream open
// longer than any single write deadline; IdleTimeout still drops a client that
// has stopped talking.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
	}
}

// serveHTTP logs "listening" only after Listen succeeds, so a taken port does
// not look like a running server. prototype is the optional sandbox listener.
func serveHTTP(ctx context.Context, srv, prototype *http.Server, logger *slog.Logger) error {
	servers := []*http.Server{srv}
	if prototype != nil {
		servers = append([]*http.Server{prototype}, servers...)
	}
	failed := make(chan error, len(servers))
	for _, server := range servers {
		ln, err := net.Listen("tcp", server.Addr)
		if err != nil {
			shutdownServers(servers)
			return err
		}
		logger.Info("listening", "addr", ln.Addr().String())
		go func(server *http.Server, ln net.Listener) {
			failed <- server.Serve(ln)
		}(server, ln)
	}

	select {
	case err := <-failed:
		shutdownServers(servers)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		return shutdownServers(servers)
	}
}

func shutdownServers(servers []*http.Server) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var failed error
	for _, server := range servers {
		if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failed = err
		}
	}
	return failed
}

// watchSignals calls stop on the first signal (graceful shutdown) and exit on
// the second, so a stuck shutdown can still be killed.
func watchSignals(signals <-chan os.Signal, stop func(), exit func(int)) {
	<-signals
	stop()
	<-signals
	exit(1)
}

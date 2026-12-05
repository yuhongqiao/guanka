package jobs_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"guanka/internal/jobs"
	"guanka/internal/store/storetest"
)

func TestJobRunsAndAFailureIsRetried(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, &flakyWorker{})
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 1}},
		Workers: workers,
	})
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := client.Insert(ctx, flakyArgs{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	startCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := client.Start(startCtx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		_ = client.Stop(stopCtx)
	}()

	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		var attempt int
		err := pool.QueryRow(ctx, `SELECT state, attempt FROM river_job WHERE id = $1`, inserted.Job.ID).Scan(&state, &attempt)
		if err != nil {
			t.Fatal(err)
		}
		if state == "completed" {
			if attempt < 2 {
				t.Fatalf("completed on attempt %d, want a retry", attempt)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("job did not complete")
}

type flakyArgs struct{}

func (flakyArgs) Kind() string { return "flaky" }

type flakyWorker struct {
	river.WorkerDefaults[flakyArgs]
}

func (flakyWorker) Work(_ context.Context, job *river.Job[flakyArgs]) error {
	if job.Attempt < 2 {
		return errors.New("try again")
	}
	return nil
}

// Keep the production ping worker referenced so a rename fails this package's build.
var _ = jobs.PingArgs{}

func TestStartDropsRiverInfoUnlessDebug(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()

	var info bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&info, &slog.HandlerOptions{Level: slog.LevelInfo}))
	client, err := jobs.Start(ctx, pool, logger, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	logger.Info("database ready")
	stopClient(t, client)
	text := info.String()
	if strings.Contains(text, "River client started") || strings.Contains(text, "Producer job counts") {
		t.Fatalf("river info leaked: %s", text)
	}
	if !strings.Contains(text, "database ready") {
		t.Fatalf("process info was filtered: %s", text)
	}

	var debug bytes.Buffer
	debugLogger := slog.New(slog.NewTextHandler(&debug, &slog.HandlerOptions{Level: slog.LevelDebug}))
	again, err := jobs.Start(ctx, pool, debugLogger, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	stopClient(t, again)
	if !strings.Contains(debug.String(), "River client started") {
		t.Fatalf("debug mode dropped river info: %s", debug.String())
	}
}

func stopClient(t *testing.T, client *jobs.Client) {
	t.Helper()
	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		t.Fatal(err)
	}
}

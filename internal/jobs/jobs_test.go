package jobs_test

import (
	"context"
	"errors"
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

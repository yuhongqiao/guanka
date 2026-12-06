package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRepoSyncRunsEveryFiveMinutes(t *testing.T) {
	if repoSyncEvery != 5*time.Minute {
		t.Fatalf("interval %s", repoSyncEvery)
	}
}

func TestRepoSyncWorkerCallsTheFallback(t *testing.T) {
	var calls int
	worker := &repoSyncWorker{sync: func(context.Context) error {
		calls++
		return nil
	}}
	if err := worker.Work(context.Background(), nil); err != nil || calls != 1 {
		t.Fatalf("calls %d %v", calls, err)
	}
	if err := (&repoSyncWorker{}).Work(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	failed := &repoSyncWorker{sync: func(context.Context) error { return errors.New("fetch failed") }}
	if err := failed.Work(context.Background(), nil); err == nil || err.Error() != "fetch failed" {
		t.Fatalf("error %v", err)
	}
}

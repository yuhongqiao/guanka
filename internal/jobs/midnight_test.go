package jobs

import (
	"context"
	"testing"
	"time"

	"github.com/riverqueue/river"
)

func TestLocalMidnight(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	schedule := localMidnight{loc: loc}
	got := schedule.Next(time.Date(2026, 11, 29, 15, 0, 0, 0, time.UTC))
	want := time.Date(2026, 11, 30, 0, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("next = %s, want %s", got, want)
	}
	if again := schedule.Next(want); !again.Equal(want.AddDate(0, 0, 1)) {
		t.Fatalf("midnight itself moves to %s", again)
	}
}

func TestBurndownWorkerUsesTheLocalDay(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	var got time.Time
	worker := burndownWorker{loc: loc, record: func(_ context.Context, day time.Time) error {
		got = day
		return nil
	}}
	if err := worker.Work(context.Background(), &river.Job[BurndownArgs]{}); err != nil {
		t.Fatal(err)
	}
	if got.Location().String() != loc.String() {
		t.Fatalf("day location = %s", got.Location())
	}
}

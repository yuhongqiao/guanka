// Package jobs starts the background queue. River owns its own tables and
// migrates them at startup; they are not in the goose files.
package jobs

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Client is the process-wide queue.
type Client = river.Client[pgx.Tx]

// Migrate creates River's tables in the pool's current schema.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

// repoSyncEvery is the fallback fetch. Webhooks are the usual path.
const repoSyncEvery = 5 * time.Minute

// Start migrates, then runs workers until ctx is cancelled. The caller Stops the client.
// record writes the daily burndown. It runs once at startup and again at each local midnight.
// syncRepos fetches every bound repository every five minutes. It does not run at startup.
func Start(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, record func(context.Context, time.Time) error, syncRepos func(context.Context) error) (*Client, error) {
	if err := Migrate(ctx, pool); err != nil {
		return nil, err
	}
	loc := clockLocation()
	workers := river.NewWorkers()
	river.AddWorker(workers, &pingWorker{})
	river.AddWorker(workers, &burndownWorker{record: record, loc: loc})
	var periodic []*river.PeriodicJob
	if syncRepos != nil {
		river.AddWorker(workers, &repoSyncWorker{sync: syncRepos})
		periodic = append(periodic, river.NewPeriodicJob(
			river.PeriodicInterval(repoSyncEvery),
			func() (river.JobArgs, *river.InsertOpts) { return RepoSyncArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: false},
		))
	}
	if record != nil {
		periodic = append(periodic, river.NewPeriodicJob(
			localMidnight{loc: loc},
			func() (river.JobArgs, *river.InsertOpts) { return BurndownArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true},
		))
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger: riverLogger(logger),
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 4},
		},
		Workers:      workers,
		PeriodicJobs: periodic,
	})
	if err != nil {
		return nil, err
	}
	if err := client.Start(ctx); err != nil {
		return nil, err
	}
	return client, nil
}

// PingArgs is a no-op job used to prove the queue runs.
type PingArgs struct{}

func (PingArgs) Kind() string { return "ping" }

type pingWorker struct{ river.WorkerDefaults[PingArgs] }

func (pingWorker) Work(context.Context, *river.Job[PingArgs]) error { return nil }

// BurndownArgs asks for one day's remaining-work snapshot.
type BurndownArgs struct{}

func (BurndownArgs) Kind() string { return "burndown" }

type burndownWorker struct {
	river.WorkerDefaults[BurndownArgs]
	record func(context.Context, time.Time) error
	loc    *time.Location
}

// RepoSyncArgs asks every bound repository to fetch its branch.
type RepoSyncArgs struct{}

func (RepoSyncArgs) Kind() string { return "repo_sync" }

type repoSyncWorker struct {
	river.WorkerDefaults[RepoSyncArgs]
	sync func(context.Context) error
}

func (w *repoSyncWorker) Work(ctx context.Context, _ *river.Job[RepoSyncArgs]) error {
	if w.sync == nil {
		return nil
	}
	return w.sync(ctx)
}

func (w *burndownWorker) Work(ctx context.Context, _ *river.Job[BurndownArgs]) error {
	if w.record == nil {
		return nil
	}
	return w.record(ctx, time.Now().In(w.loc))
}

// localMidnight is the next 00:00 in the deployment timezone.
type localMidnight struct{ loc *time.Location }

func (s localMidnight) Next(current time.Time) time.Time {
	loc := s.loc
	if loc == nil {
		loc = time.Local
	}
	local := current.In(loc)
	next := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	if !next.After(current) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// riverLogger keeps River's periodic info (job counts, cleaner, reindexer) out of
// the process log. Debug logging passes the logger through unchanged. The
// process logger itself is not wrapped, so its own info lines stay.
func riverLogger(logger *slog.Logger) *slog.Logger {
	if logger == nil {
		logger = slog.Default()
	}
	if logger.Enabled(context.Background(), slog.LevelDebug) {
		return logger
	}
	return slog.New(&minLevelHandler{level: slog.LevelWarn, inner: logger.Handler()})
}

// minLevelHandler drops records below level. WithAttrs and WithGroup keep the floor.
type minLevelHandler struct {
	level slog.Level
	inner slog.Handler
}

func (h *minLevelHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

func (h *minLevelHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level < h.level {
		return nil
	}
	return h.inner.Handle(ctx, record)
}

func (h *minLevelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &minLevelHandler{level: h.level, inner: h.inner.WithAttrs(attrs)}
}

func (h *minLevelHandler) WithGroup(name string) slog.Handler {
	return &minLevelHandler{level: h.level, inner: h.inner.WithGroup(name)}
}

func clockLocation() *time.Location {
	name := os.Getenv("TZ")
	if name == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.Local
	}
	return loc
}

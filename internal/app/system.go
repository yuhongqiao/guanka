package app

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/store/storedb"
)

// JobFailure is one discarded background job, without its stack.
type JobFailure struct {
	ID    string    `json:"id"`
	Kind  string    `json:"kind"`
	Error string    `json:"error"`
	At    time.Time `json:"at"`
}

// SystemInfo is the read-only operations page.
type SystemInfo struct {
	Version          string       `json:"version"`
	MigrationVersion int64        `json:"migrationVersion"`
	Queued           int          `json:"queued"`
	Running          int          `json:"running"`
	Failed           int          `json:"failed"`
	RecentFailures   []JobFailure `json:"recentFailures"`
	DiskBytes        int64        `json:"diskBytes"`
	PublicURL        string       `json:"publicUrl"`
	PrototypeURL     string       `json:"prototypeUrl"`
}

// ReadSystem returns the version, the database migration, and the background-job counts.
// version is the API version. The caller passes it so this package does not import the HTTP layer.
// A database that has not created the job table yet reports zero jobs.
func (s *Service) ReadSystem(ctx context.Context, actor Actor, version string) (SystemInfo, error) {
	if err := s.tx(ctx, nil, func(q *storedb.Queries) error {
		_, err := s.requireAdmin(ctx, q, actor)
		return err
	}); err != nil {
		return SystemInfo{}, err
	}
	info := SystemInfo{
		Version: version, PublicURL: s.publicURL, PrototypeURL: s.prototypeURL,
		RecentFailures: []JobFailure{},
	}
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM goose_db_version`).Scan(&info.MigrationVersion); err != nil && !missingTable(err) {
		return SystemInfo{}, err
	}
	queued, running, failed, recent, err := s.jobStats(ctx)
	if err != nil {
		return SystemInfo{}, err
	}
	info.Queued, info.Running, info.Failed = queued, running, failed
	if recent != nil {
		info.RecentFailures = recent
	}
	info.DiskBytes = diskUsage(s.files.Dir)
	return info, nil
}

func (s *Service) jobStats(ctx context.Context) (int, int, int, []JobFailure, error) {
	var queued, running, failed int64
	err := s.pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE state IN ('available', 'pending', 'scheduled', 'retryable')),
			count(*) FILTER (WHERE state = 'running'),
			count(*) FILTER (WHERE state = 'discarded')
		FROM river_job`).Scan(&queued, &running, &failed)
	if missingTable(err) {
		return 0, 0, 0, []JobFailure{}, nil
	}
	if err != nil {
		return 0, 0, 0, nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, kind,
			left(coalesce(errors[array_length(errors, 1)]->>'error', ''), 200),
			coalesce(finalized_at, created_at)
		FROM river_job
		WHERE state = 'discarded'
		ORDER BY finalized_at DESC NULLS LAST
		LIMIT 5`)
	if err != nil {
		return 0, 0, 0, nil, err
	}
	defer rows.Close()
	recent := []JobFailure{}
	for rows.Next() {
		var item JobFailure
		if err := rows.Scan(&item.ID, &item.Kind, &item.Error, &item.At); err != nil {
			return 0, 0, 0, nil, err
		}
		recent = append(recent, item)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, 0, nil, err
	}
	return int(queued), int(running), int(failed), recent, nil
}

func missingTable(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "42P01"
}

func diskUsage(dir string) int64 {
	if dir == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry == nil || entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}

package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migrate applies every embedded migration that is not already recorded.
// The server calls it on startup. Running it twice leaves the database unchanged.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	return withMigrations(ctx, pool, func(ctx context.Context, provider *goose.Provider) error {
		_, err := provider.Up(ctx)
		return err
	})
}

// MigrateDown rolls every migration back. Tests use it to prove the down script
// returns an empty database; a rehearsed rollback can use it the same way.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool) error {
	return withMigrations(ctx, pool, func(ctx context.Context, provider *goose.Provider) error {
		_, err := provider.DownTo(ctx, 0)
		return err
	})
}

func withMigrations(ctx context.Context, pool *pgxpool.Pool, run func(context.Context, *goose.Provider) error) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err := run(ctx, provider); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	return nil
}

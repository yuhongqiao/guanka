// Package storetest opens a migrated database schema that belongs to one test.
// DATABASE_URL_TEST must point at PostgreSQL. Each call creates a schema, migrates
// it, and drops it when the test ends, so tests cannot see each other's rows.
// River's tables are created too, the same way the server migrates them at startup.
package storetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/jobs"
	"guanka/internal/store"
)

// Pool returns a pool whose search_path is a fresh schema with the application tables and River's job tables.
// The test fails if DATABASE_URL_TEST is unset: a skipped database test would
// let make check pass without ever running the migration.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL_TEST")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL_TEST is not set")
	}

	schema, err := newSchemaName()
	if err != nil {
		t.Fatalf("schema name: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	admin, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		closeConn(t, admin)
		t.Fatalf("create schema %s: %v", schema, err)
	}

	pool, err := store.OpenInSchema(ctx, databaseURL, schema)
	if err != nil {
		if derr := dropSchema(admin, schema); derr != nil {
			t.Errorf("drop schema %s: %v", schema, derr)
		}
		closeConn(t, admin)
		t.Fatalf("open test schema: %v", err)
	}
	if err := store.Migrate(ctx, pool); err != nil {
		pool.Close()
		if derr := dropSchema(admin, schema); derr != nil {
			t.Errorf("drop schema %s: %v", schema, derr)
		}
		closeConn(t, admin)
		t.Fatalf("migrate test schema: %v", err)
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		pool.Close()
		if derr := dropSchema(admin, schema); derr != nil {
			t.Errorf("drop schema %s: %v", schema, derr)
		}
		closeConn(t, admin)
		t.Fatalf("migrate river: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		if err := dropSchema(admin, schema); err != nil {
			t.Errorf("drop schema %s: %v", schema, err)
		}
		closeConn(t, admin)
	})
	return pool
}

func newSchemaName() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "t_" + hex.EncodeToString(buf[:]), nil
}

func dropSchema(admin *pgx.Conn, schema string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := admin.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
	return err
}

func closeConn(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	if err := conn.Close(context.Background()); err != nil {
		t.Errorf("close test database connection: %v", err)
	}
}

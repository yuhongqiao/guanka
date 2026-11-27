package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/store"
	"guanka/internal/store/storedb"
	"guanka/internal/store/storetest"
)

func TestInTxCommitsAndRollsBack(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()

	err := store.InTx(ctx, pool, func(q *storedb.Queries) error {
		_, err := q.InsertUser(ctx, storedb.InsertUserParams{
			Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: true,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	n, err := storedb.New(pool).CountUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("users = %d, want 1", n)
	}

	err = store.InTx(ctx, pool, func(q *storedb.Queries) error {
		if _, err := q.InsertUser(ctx, storedb.InsertUserParams{
			Email: "grace@example.com", Name: "Grace", PasswordHash: "x", IsAdmin: false,
		}); err != nil {
			return err
		}
		return errors.New("business failed")
	})
	if err == nil || err.Error() != "business failed" {
		t.Fatalf("err = %v", err)
	}
	n, err = storedb.New(pool).CountUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("users after rollback = %d, want 1", n)
	}
}

func TestInTxRollbackOnPanic(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("expected a panic")
			}
		}()
		_ = store.InTx(ctx, pool, func(q *storedb.Queries) error {
			if _, err := q.InsertUser(ctx, storedb.InsertUserParams{
				Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
			}); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	n, err := storedb.New(pool).CountUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("users after panic = %d, want 0", n)
	}
}

func TestInTxRollsBackWhenActivityInsertFails(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()
	err := store.InTx(ctx, pool, func(q *storedb.Queries) error {
		id, err := q.InsertUser(ctx, storedb.InsertUserParams{
			Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
		})
		if err != nil {
			return err
		}
		_, err = q.InsertActivity(ctx, storedb.InsertActivityParams{
			ActorKind:   "nope",
			ActorUserID: &id,
			Source:      "web",
			Action:      "user.created",
			ObjectType:  "user",
			ObjectID:    &id,
			Detail:      []byte(`{}`),
		})
		return err
	})
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" {
		t.Fatalf("err = %v, want check violation", err)
	}
	n, err := storedb.New(pool).CountUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

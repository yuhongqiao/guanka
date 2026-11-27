package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/store"
	"guanka/internal/store/storedb"
	"guanka/internal/store/storetest"
)

func TestRecordAndListActivity(t *testing.T) {
	pool := storetest.Pool(t)
	svc := New(pool)
	ctx := context.Background()
	q := storedb.New(pool)

	var userID, projectID, agentID uuid.UUID
	err := store.InTx(ctx, pool, func(tx *storedb.Queries) error {
		var err error
		userID, err = tx.InsertUser(ctx, storedb.InsertUserParams{
			Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
		})
		if err != nil {
			return err
		}
		projectID, err = tx.InsertProject(ctx, storedb.InsertProjectParams{
			Code: "shop", Name: "Shop", OwnerID: userID,
		})
		if err != nil {
			return err
		}
		agentID, err = tx.InsertAgent(ctx, storedb.InsertAgentParams{
			ProjectID: projectID, Name: "Claude", Kind: "claude", OwnerID: userID, TokenHash: []byte("hash-1"),
		})
		if err != nil {
			return err
		}
		if err := svc.record(ctx, tx, Human(userID, SourceWeb), ActivityInput{
			ProjectID: &projectID, Action: "project.created", ObjectType: "project", ObjectID: &projectID, Label: "shop",
		}); err != nil {
			return err
		}
		return svc.record(ctx, tx, Agent(agentID, userID, SourceMCP), ActivityInput{
			ProjectID: &projectID, Action: "task.claimed", ObjectType: "task", Label: "REQ-012/T3",
			Detail: map[string]any{"from": "not_started", "to": "in_progress"},
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	rows, err := q.ListProjectActivity(ctx, storedb.ListProjectActivityParams{
		ProjectID: &projectID, Limit: 50, Offset: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if !rows[0].CreatedAt.After(rows[1].CreatedAt) && !rows[0].CreatedAt.Equal(rows[1].CreatedAt) {
		t.Fatalf("newest first: %s then %s", rows[0].CreatedAt, rows[1].CreatedAt)
	}
	if rows[0].Action != "task.claimed" {
		t.Fatalf("newest action = %s", rows[0].Action)
	}
	if rows[0].OwnerName != "Ada" || rows[0].AgentName != "Claude" {
		t.Fatalf("agent row owner=%q agent=%q", rows[0].OwnerName, rows[0].AgentName)
	}
	var detail map[string]any
	if err := json.Unmarshal(rows[0].Detail, &detail); err != nil {
		t.Fatal(err)
	}
	if detail["label"] != "REQ-012/T3" {
		t.Fatalf("label = %v", detail["label"])
	}
	total, err := q.CountProjectActivity(ctx, &projectID)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Fatalf("total = %d", total)
	}
	page, err := q.ListProjectActivity(ctx, storedb.ListProjectActivityParams{
		ProjectID: &projectID, Limit: 1, Offset: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].Action != "project.created" {
		t.Fatalf("page = %+v", page)
	}
}

func TestRecordRejectsBadActionBeforeInsert(t *testing.T) {
	pool := storetest.Pool(t)
	svc := New(pool)
	ctx := context.Background()
	err := store.InTx(ctx, pool, func(tx *storedb.Queries) error {
		id, err := tx.InsertUser(ctx, storedb.InsertUserParams{
			Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
		})
		if err != nil {
			return err
		}
		return svc.record(ctx, tx, Human(id, SourceWeb), ActivityInput{
			Action: "User.Created", ObjectType: "user", ObjectID: &id,
		})
	})
	if err == nil {
		t.Fatal("expected a bad action")
	}
	n, err := storedb.New(pool).CountUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("users = %d, want 0", n)
	}
}

func TestRecordSameTransactionKeepsOrder(t *testing.T) {
	pool := storetest.Pool(t)
	svc := New(pool)
	ctx := context.Background()
	var projectID uuid.UUID
	err := store.InTx(ctx, pool, func(tx *storedb.Queries) error {
		userID, err := tx.InsertUser(ctx, storedb.InsertUserParams{
			Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
		})
		if err != nil {
			return err
		}
		projectID, err = tx.InsertProject(ctx, storedb.InsertProjectParams{
			Code: "shop", Name: "Shop", OwnerID: userID,
		})
		if err != nil {
			return err
		}
		actor := Human(userID, SourceWeb)
		if err := svc.record(ctx, tx, actor, ActivityInput{
			ProjectID: &projectID, Action: "comment.added", ObjectType: "comment", Label: "first",
		}); err != nil {
			return err
		}
		return svc.record(ctx, tx, actor, ActivityInput{
			ProjectID: &projectID, Action: "comment.added", ObjectType: "comment", Label: "second",
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := storedb.New(pool).ListProjectActivity(ctx, storedb.ListProjectActivityParams{
		ProjectID: &projectID, Limit: 10, Offset: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	if !rows[0].CreatedAt.After(rows[1].CreatedAt) {
		t.Fatalf("clock_timestamp did not order the two rows: %s , %s", rows[0].CreatedAt, rows[1].CreatedAt)
	}
}

func TestMapDBError(t *testing.T) {
	pool := storetest.Pool(t)
	ctx := context.Background()
	q := storedb.New(pool)
	if _, err := q.InsertUser(ctx, storedb.InsertUserParams{
		Email: "ada@example.com", Name: "Ada", PasswordHash: "x", IsAdmin: false,
	}); err != nil {
		t.Fatal(err)
	}
	_, err := q.InsertUser(ctx, storedb.InsertUserParams{
		Email: "Ada@example.com", Name: "Ada Two", PasswordHash: "x", IsAdmin: false,
	})
	mapped := MapDBError(err, map[string]string{"user_email_key": "body.email"})
	var exists *AlreadyExistsError
	if !errors.As(mapped, &exists) || exists.Location != "body.email" {
		t.Fatalf("mapped = %v", mapped)
	}

	_, err = q.GetUserByEmail(ctx, "missing@example.com")
	if !errors.Is(MapDBError(err, nil), ErrNotFound) {
		t.Fatalf("missing user = %v", MapDBError(err, nil))
	}

	_, err = q.InsertUser(ctx, storedb.InsertUserParams{
		Email: "blank@example.com", Name: "   ", PasswordHash: "x", IsAdmin: false,
	})
	mapped = MapDBError(err, nil)
	var pg *pgconn.PgError
	if !errors.As(mapped, &pg) || pg.Code != "23514" {
		t.Fatalf("check violation = %v", mapped)
	}
}

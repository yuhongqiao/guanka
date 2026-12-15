package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/store"
	"guanka/internal/store/storedb"
	"guanka/internal/store/storetest"
)

func TestMigrationIsIdempotentAndReversible(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)

	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	got := tableNames(t, pool)
	for _, name := range []string{
		"user", "session", "project", "member", "agent", "phase_config", "requirement", "requirement_phase", "task", "review", "review_vote", "activity",
		"department", "effort", "bug", "test_case", "test_run", "test_run_case", "doc", "doc_version", "attachment", "sprint",
		"dependency", "dependency_requirement", "environment", "deployment", "deployment_requirement", "credential", "credential_grant", "plan_change", "requirement_revision",
		"notification", "notify_hook", "system_setting", "burndown_snapshot", "repo", "artifact", "lint_issue",
		"plan_line", "task_dependency", "milestone", "milestone_task",
	} {
		if !slices.Contains(got, name) {
			t.Errorf("missing table %s", name)
		}
	}

	ok, err := storedb.New(pool).Ping(ctx)
	if err != nil || ok != 1 {
		t.Fatalf("Ping() = %d, %v", ok, err)
	}

	if err := store.MigrateDown(ctx, pool); err != nil {
		t.Fatalf("migrate down: %v", err)
	}
	left := tableNames(t, pool)
	left = slices.DeleteFunc(left, func(name string) bool {
		return name == "goose_db_version" || strings.HasPrefix(name, "river_")
	})
	if len(left) != 0 {
		t.Fatalf("tables after down: %v", left)
	}
	if err := store.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate after down: %v", err)
	}
}

func TestEveryUpdatedAtColumnHasTheTrigger(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	rows, err := pool.Query(ctx, `
		SELECT c.relname
		FROM pg_class AS c
		JOIN pg_namespace AS n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema()
		  AND c.relkind = 'r'
		  AND c.relname NOT LIKE 'river_%'
		  AND c.relname <> 'goose_db_version'
		  AND EXISTS (
		    SELECT 1 FROM information_schema.columns AS col
		    WHERE col.table_schema = current_schema()
		      AND col.table_name = c.relname
		      AND col.column_name = 'updated_at'
		  )
		  AND NOT EXISTS (
		    SELECT 1 FROM pg_trigger AS trg
		    WHERE trg.tgrelid = c.oid AND NOT trg.tgisinternal AND trg.tgname = 'set_updated_at'
		  )
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		missing = append(missing, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Fatalf("updated_at without set_updated_at: %v", missing)
	}
}

func TestEachTestSchemaKeepsItsOwnRows(t *testing.T) {
	ctx := context.Background()
	a := storetest.Pool(t)
	b := storetest.Pool(t)
	if _, err := a.Exec(ctx, `INSERT INTO "user" (email, name, password_hash) VALUES ('ada@example.com', 'Ada', 'hash')`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := b.QueryRow(ctx, `SELECT count(*) FROM "user"`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("second schema saw %d users", n)
	}
}

func TestSchemaRules(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)

	var userID, projectID, versionID string
	err := pool.QueryRow(ctx, `
		INSERT INTO "user" (email, name, password_hash)
		VALUES ('ada@example.com', 'Ada', 'hash')
		RETURNING id::text`).Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO project (code, name, owner_id)
		VALUES ('shop', 'Shop', $1)
		RETURNING id::text, requirement_seq`, userID).Scan(&projectID, new(int))
	if err != nil {
		t.Fatal(err)
	}
	var seq int
	if err := pool.QueryRow(ctx, `SELECT requirement_seq FROM project WHERE id = $1`, projectID).Scan(&seq); err != nil {
		t.Fatal(err)
	}
	if seq != 0 {
		t.Fatalf("requirement_seq = %d, want 0", seq)
	}

	_, err = pool.Exec(ctx, `INSERT INTO "user" (email, name, password_hash) VALUES ('Ada@example.com', 'Ada Again', 'hash')`)
	if !isUnique(err) {
		t.Fatalf("duplicate email error = %v, want unique violation", err)
	}

	_, err = pool.Exec(ctx, `INSERT INTO member (project_id, kind, role) VALUES ($1, 'human', 'manager')`, projectID)
	if !isCheck(err) {
		t.Fatalf("human member without a user: %v, want a check violation", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO version (project_id, code) VALUES ($1, 'v1.0') RETURNING id::text`, projectID).Scan(&versionID)
	if err != nil {
		t.Fatal(err)
	}
	var requirementID string
	err = pool.QueryRow(ctx, `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 1, 'REQ-001', 'Checkout')
		RETURNING id::text`, projectID, versionID).Scan(&requirementID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 1, 'REQ-999', 'Again')`, projectID, versionID)
	if !isUnique(err) {
		t.Fatalf("duplicate requirement number error = %v", err)
	}

	var phaseVersion int
	var forced bool
	err = pool.QueryRow(ctx, `
		INSERT INTO requirement_phase (requirement_id, phase, status)
		VALUES ($1, 'requirement', 'in_progress')
		RETURNING version, forced_open`, requirementID).Scan(&phaseVersion, &forced)
	if err != nil {
		t.Fatal(err)
	}
	if phaseVersion != 1 || forced {
		t.Fatalf("phase version = %d forced = %v", phaseVersion, forced)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO requirement_phase (requirement_id, phase, status)
		VALUES ($1, 'prototype', 'blocked')`, requirementID)
	if !isCheck(err) {
		t.Fatalf("blocked phase without a blocker: %v, want a check violation", err)
	}

	var taskVersion int
	err = pool.QueryRow(ctx, `
		INSERT INTO task (version_id, phase, number, code, name)
		VALUES ($1, 'development', 1, 'T1', 'Scaffold')
		RETURNING version`, versionID).Scan(&taskVersion)
	if err != nil {
		t.Fatal(err)
	}
	if taskVersion != 1 {
		t.Fatalf("task version = %d", taskVersion)
	}
	var requirement2 string
	err = pool.QueryRow(ctx, `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 2, 'REQ-002', 'Refund')
		RETURNING id::text`, projectID, versionID).Scan(&requirement2)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO task (version_id, requirement_id, phase, number, code, name)
		VALUES ($1, $2, 'development', 1, 'T1', 'One')`, versionID, requirementID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO task (version_id, requirement_id, phase, number, code, name)
		VALUES ($1, $2, 'development', 1, 'T1', 'Also one')`, versionID, requirement2)
	if err != nil {
		t.Fatalf("another requirement should be allowed its own T1: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO task (version_id, phase, number, code, name)
		VALUES ($1, 'development', 1, 'T1', 'Again')`, versionID)
	if !isUnique(err) {
		t.Fatalf("duplicate version-level task number: %v", err)
	}

	var before, after time.Time
	if err := pool.QueryRow(ctx, `SELECT updated_at FROM "user" WHERE id = $1`, userID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	if err := pool.QueryRow(ctx, `
		UPDATE "user" SET name = 'Ada Lovelace' WHERE id = $1 RETURNING updated_at`, userID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !after.After(before) {
		t.Fatalf("updated_at = %s, want it after %s", after, before)
	}
}

func TestConditionalReviewAndVoteNeedIssuesAndDeadline(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	shop := seedProject(t, pool, "shop")
	otherApprover := insertID(t, pool, `
		INSERT INTO "user" (email, name, password_hash)
		VALUES ('bob@example.com', 'Bob', 'hash')
		RETURNING id::text`)

	const vote = `
		INSERT INTO review_vote (review_id, user_id, conclusion, issues, deadline)
		VALUES ($1, $2, $3, $4, $5)`
	const conclude = `UPDATE review SET status = $2, issues = $3, deadline = $4 WHERE id = $1`

	incomplete := []struct {
		name     string
		issues   string
		deadline any
	}{
		{name: "no issues", issues: "", deadline: "2026-12-31"},
		{name: "blank issues", issues: "  ", deadline: "2026-12-31"},
		{name: "no deadline", issues: "Refund copy still in draft", deadline: nil},
	}
	for _, tt := range incomplete {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, vote, shop.review, shop.user, "conditional", tt.issues, tt.deadline)
			wantViolation(t, err, "23514", "review_vote_conditional_check")
			_, err = pool.Exec(ctx, conclude, shop.review, "conditional", tt.issues, tt.deadline)
			wantViolation(t, err, "23514", "review_conditional_check")
		})
	}

	if _, err := pool.Exec(ctx, vote, shop.review, otherApprover, "pass", "", nil); err != nil {
		t.Fatalf("pass vote without issues: %v", err)
	}
	if _, err := pool.Exec(ctx, vote, shop.review, shop.user, "conditional", "Refund copy still in draft", "2026-12-31"); err != nil {
		t.Fatalf("conditional vote with issues and a deadline: %v", err)
	}
	if _, err := pool.Exec(ctx, conclude, shop.review, "passed", "", nil); err != nil {
		t.Fatalf("passed review without issues: %v", err)
	}
	if _, err := pool.Exec(ctx, conclude, shop.review, "conditional", "Refund copy still in draft", "2026-12-31"); err != nil {
		t.Fatalf("conditional review with issues and a deadline: %v", err)
	}
}

func TestPendingReviewPhaseCannotBeBlocked(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	shop := seedProject(t, pool, "shop")
	blocker := insertID(t, pool, `
		INSERT INTO blocker (project_id, summary) VALUES ($1, 'Waiting for the payment sandbox')
		RETURNING id::text`, shop.id)

	const block = `
		INSERT INTO requirement_phase (requirement_id, phase, status, blocker_id, blocked_from)
		VALUES ($1, $2, 'blocked', $3, $4)`
	_, err := pool.Exec(ctx, block, shop.requirement, "requirement", blocker, "pending_review")
	wantViolation(t, err, "23514", "requirement_phase_blocked_check")

	for _, tt := range []struct{ phase, from string }{
		{"prototype", "not_started"},
		{"design", "in_progress"},
	} {
		if _, err := pool.Exec(ctx, block, shop.requirement, tt.phase, blocker, tt.from); err != nil {
			t.Errorf("block %s from %s: %v", tt.phase, tt.from, err)
		}
	}
}

func TestCancelledTaskNeedsAReason(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	shop := seedProject(t, pool, "shop")

	const cancelled = `
		INSERT INTO task (version_id, requirement_id, phase, number, code, name, status, cancel_reason)
		VALUES ($1, $2, 'development', 1, 'T1', 'Scaffold', 'cancelled', $3)`
	for _, reason := range []string{"", "  "} {
		_, err := pool.Exec(ctx, cancelled, shop.version, shop.requirement, reason)
		wantViolation(t, err, "23514", "task_cancel_reason_check")
	}
	if _, err := pool.Exec(ctx, cancelled, shop.version, shop.requirement, "Merged into T2"); err != nil {
		t.Fatalf("cancelled task with a reason: %v", err)
	}
}

func TestRowsCannotPointAcrossProjectsOrVersions(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	shop := seedProject(t, pool, "shop")
	bank := seedProject(t, pool, "bank")
	const addAgent = `
		INSERT INTO agent (project_id, name, kind, owner_id, token_hash)
		VALUES ($1, 'Claude', 'claude', $2, $3)
		RETURNING id::text`
	shopAgent := insertID(t, pool, addAgent, shop.id, shop.user, []byte("shop-token"))
	bankAgent := insertID(t, pool, addAgent, bank.id, bank.user, []byte("bank-token"))
	shopV2 := insertID(t, pool, `INSERT INTO version (project_id, code) VALUES ($1, 'v2.0') RETURNING id::text`, shop.id)

	const addMember = `INSERT INTO member (project_id, kind, agent_id, role) VALUES ($1, 'agent', $2, 'developer')`
	const addTask = `
		INSERT INTO task (version_id, requirement_id, phase, number, code, name)
		VALUES ($1, $2, 'development', 1, 'T1', 'Scaffold')`
	tests := []struct {
		name       string
		sql        string
		args       []any
		constraint string // empty when the row is allowed
	}{
		{
			name:       "member is an agent of another project",
			sql:        addMember,
			args:       []any{shop.id, bankAgent},
			constraint: "member_agent_project_fkey",
		},
		{name: "member is an agent of its project", sql: addMember, args: []any{shop.id, shopAgent}},
		{
			name: "requirement in a version of another project",
			sql: `
				INSERT INTO requirement (project_id, version_id, number, code, name)
				VALUES ($1, $2, 2, 'REQ-002', 'Refund')`,
			args:       []any{shop.id, bank.version},
			constraint: "requirement_version_project_fkey",
		},
		{
			name:       "task in another version than its requirement",
			sql:        addTask,
			args:       []any{shopV2, shop.requirement},
			constraint: "task_requirement_version_fkey",
		},
		{name: "task in its requirement's version", sql: addTask, args: []any{shop.version, shop.requirement}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, tt.sql, tt.args...)
			if tt.constraint == "" {
				if err != nil {
					t.Fatalf("allowed row was refused: %v", err)
				}
				return
			}
			wantViolation(t, err, "23503", tt.constraint)
		})
	}
}

func TestOpenInSchemaRejectsOddNames(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := store.OpenInSchema(ctx, "postgres://guanka:guanka@localhost:5432/guanka", "public;drop"); err == nil {
		t.Fatal("OpenInSchema accepted a schema name that is not an identifier")
	}
}

func tableNames(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'
		ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return names
}

func isUnique(err error) bool {
	return pgCode(err) == "23505"
}

func isCheck(err error) bool {
	return pgCode(err) == "23514"
}

func pgCode(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code
	}
	return ""
}

// wantViolation fails the test unless err is SQLSTATE code raised by constraint.
// The name proves the row broke the rule under test and not some other constraint.
func wantViolation(t *testing.T, err error, code, constraint string) {
	t.Helper()
	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		t.Fatalf("error = %v, want SQLSTATE %s from %s", err, code, constraint)
	}
	if pg.Code != code || pg.ConstraintName != constraint {
		t.Fatalf("error = SQLSTATE %s from %q (%s), want SQLSTATE %s from %s", pg.Code, pg.ConstraintName, pg.Message, code, constraint)
	}
}

// seeded is one project with an owner, a version, a requirement in that version
// and a pending review of the version's requirement phase.
type seeded struct {
	user, id, version, requirement, review string
}

// seedProject inserts a seeded project. code keeps several projects apart in one schema.
func seedProject(t *testing.T, pool *pgxpool.Pool, code string) seeded {
	t.Helper()
	var p seeded
	p.user = insertID(t, pool, `
		INSERT INTO "user" (email, name, password_hash) VALUES ($1, 'Ada', 'hash')
		RETURNING id::text`, code+"@example.com")
	p.id = insertID(t, pool, `
		INSERT INTO project (code, name, owner_id) VALUES ($1, $1, $2)
		RETURNING id::text`, code, p.user)
	p.version = insertID(t, pool, `
		INSERT INTO version (project_id, code) VALUES ($1, 'v1.0')
		RETURNING id::text`, p.id)
	p.requirement = insertID(t, pool, `
		INSERT INTO requirement (project_id, version_id, number, code, name) VALUES ($1, $2, 1, 'REQ-001', 'Checkout')
		RETURNING id::text`, p.id, p.version)
	p.review = insertID(t, pool, `
		INSERT INTO review (version_id, phase, applicant_kind, applicant_user_id) VALUES ($1, 'requirement', 'human', $2)
		RETURNING id::text`, p.version, p.user)
	return p
}

// insertID runs an INSERT … RETURNING id::text and returns the id.
func insertID(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("insert: %v\n%s", err, sql)
	}
	return id
}

package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/store/storetest"
)

func TestPhase1Constraints(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	userID := insertUser(t, pool, "ada@example.com", true)
	var role string
	var admin bool
	if err := pool.QueryRow(ctx, `SELECT global_role, is_admin FROM "user" WHERE id = $1`, userID).Scan(&role, &admin); err != nil {
		t.Fatal(err)
	}
	if role != "admin" || !admin {
		t.Fatalf("admin backfill = %s admin=%v", role, admin)
	}
	plain := insertUser(t, pool, "bea@example.com", false)
	if err := pool.QueryRow(ctx, `SELECT global_role, is_admin FROM "user" WHERE id = $1`, plain).Scan(&role, &admin); err != nil {
		t.Fatal(err)
	}
	if role != "user" || admin {
		t.Fatalf("plain user = %s admin=%v", role, admin)
	}
	if _, err := pool.Exec(ctx, `UPDATE "user" SET global_role = 'manager' WHERE id = $1`, plain); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT is_admin FROM "user" WHERE id = $1`, plain).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if admin {
		t.Fatal("a manager was stored as an administrator")
	}

	projectID := insertProject(t, pool, userID)
	if _, err := pool.Exec(ctx, `UPDATE project SET starts_on = '2026-02-01', ends_on = '2026-01-01' WHERE id = $1`, projectID); !isCheck(err) {
		t.Fatalf("end before start: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE project SET starts_on = '2026-01-01', ends_on = '2026-02-01', summary = '收银' WHERE id = $1`, projectID); err != nil {
		t.Fatal(err)
	}

	versionID := insertVersion(t, pool, projectID)
	reqID := insertRequirement(t, pool, projectID, versionID)
	var phaseID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO requirement_phase (requirement_id, phase, status)
		VALUES ($1, 'requirement', 'passed') RETURNING id::text`, reqID).Scan(&phaseID); err != nil {
		t.Fatal(err)
	}
	var started, passed bool
	if err := pool.QueryRow(ctx, `SELECT started_at IS NOT NULL, passed_at IS NOT NULL FROM requirement_phase WHERE id = $1`, phaseID).Scan(&started, &passed); err != nil {
		t.Fatal(err)
	}
	// The backfill only covers rows that existed before this migration. A new
	// passed row does not fill the times; the application does that on transition.
	if started || passed {
		t.Fatalf("new row started=%v passed=%v", started, passed)
	}

	if _, err := pool.Exec(ctx, `UPDATE task SET priority = 0 WHERE id = $1`, insertTask(t, pool, versionID, reqID)); !isCheck(err) {
		t.Fatalf("priority 0: %v", err)
	}
	taskID := insertTask(t, pool, versionID, reqID)
	if _, err := pool.Exec(ctx, `UPDATE task SET priority = 1, estimate_hours = 2 WHERE id = $1`, taskID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO effort (task_id, actor_kind, user_id, spent_on, hours)
		VALUES ($1, 'human', $2, '2026-11-28', 0)`, taskID, userID); !isCheck(err) {
		t.Fatalf("zero hours: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO effort (task_id, actor_kind, user_id, spent_on, hours, note)
		VALUES ($1, 'human', $2, '2026-11-28', 1.5, '写退货')`, taskID, userID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO bug (project_id, number, code, title, severity, reporter_kind, reporter_user_id, status, resolution)
		VALUES ($1, 1, 'BUG-1', '打不开', 1, 'human', $2, 'active', 'fixed')`, projectID, userID); !isCheck(err) {
		t.Fatalf("active bug with a resolution: %v", err)
	}
	var bugID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO bug (project_id, number, code, title, severity, reporter_kind, reporter_user_id)
		VALUES ($1, 1, 'BUG-1', '打不开', 1, 'human', $2) RETURNING id::text`, projectID, userID).Scan(&bugID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE bug SET status = 'resolved', resolution = 'duplicate', resolved_at = now() WHERE id = $1`, bugID); !isCheck(err) {
		t.Fatalf("duplicate without a target: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE bug SET status = 'resolved', resolution = 'fixed', resolved_at = now() WHERE id = $1`, bugID); err != nil {
		t.Fatal(err)
	}

	var dept [6]string
	for i := range dept {
		parent := any(nil)
		if i > 0 {
			parent = dept[i-1]
		}
		err := pool.QueryRow(ctx, `
			INSERT INTO department (name, parent_id) VALUES ($1, $2) RETURNING id::text`,
			"层", parent).Scan(&dept[i])
		if i < 5 && err != nil {
			t.Fatalf("level %d: %v", i+1, err)
		}
		if i == 5 && !isCheck(err) {
			t.Fatalf("level 6: %v", err)
		}
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO doc (project_id, path, title) VALUES ($1, '  ', '空')`, projectID); !isCheck(err) {
		t.Fatalf("blank doc path: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO doc (project_id, path, title, body) VALUES ($1, '方案/接口', '接口', '正文')`, projectID); err != nil {
		t.Fatal(err)
	}

	var repoID string
	if err := pool.QueryRow(ctx, `INSERT INTO repo (project_id, url) VALUES ($1, 'https://example.com/shop.git') RETURNING id::text`, projectID).Scan(&repoID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO repo (project_id, url) VALUES ($1, 'https://example.com/other.git')`, projectID); !isUnique(err) {
		t.Fatalf("second repo: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO lint_issue (repo_id, path, rule, message) VALUES ($1, 'docs/a.md', 'front', '缺标题')`, repoID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO lint_issue (repo_id, path, rule, message) VALUES ($1, 'docs/a.md', 'front', '又一条')`, repoID); !isUnique(err) {
		t.Fatalf("duplicate open lint: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO lint_issue (repo_id, path, rule, message, resolved_at)
		VALUES ($1, 'docs/a.md', 'front', '已修', now())`, repoID); err != nil {
		t.Fatal(err)
	}

	rejects := []string{
		`UPDATE project SET status = 'archived' WHERE id = '` + projectID + `'`,
		`UPDATE "user" SET failed_logins = -1 WHERE id = '` + userID + `'`,
		`UPDATE "user" SET global_role = 'owner' WHERE id = '` + userID + `'`,
		`INSERT INTO test_case (project_id, number, code, title, kind) VALUES ('` + projectID + `', 1, 'C-1', '退货', 'manual')`,
		`INSERT INTO test_case (project_id, number, code, title) VALUES ('` + projectID + `', 0, 'C-0', '退货')`,
		`INSERT INTO notify_hook (project_id, kind, address) VALUES ('` + projectID + `', 'email', 'https://example.com')`,
		`INSERT INTO attachment (project_id, object_type, object_id, filename, size_bytes, sha256, uploader_id)
		 VALUES ('` + projectID + `', 'nope', '` + userID + `', 'a.png', 1, decode(repeat('ab', 32), 'hex'), '` + userID + `')`,
		`INSERT INTO system_setting (key, value) VALUES ('  ', '{}')`,
		`INSERT INTO burndown_snapshot (version_id, day, remaining_tasks) VALUES ('` + versionID + `', '2026-11-28', -1)`,
	}
	for _, sql := range rejects {
		if _, err := pool.Exec(ctx, sql); !isCheck(err) {
			t.Fatalf("expected a check failure for %s: %v", sql, err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO test_case (project_id, number, code, title) VALUES ($1, 1, 'C-1', '退货')`, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO system_setting (key, value) VALUES ('mail', '{"host":"smtp.example.com"}')`); err != nil {
		t.Fatal(err)
	}
}

func insertUser(t *testing.T, pool *pgxpool.Pool, email string, admin bool) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO "user" (email, name, password_hash, is_admin) VALUES ($1, 'Ada', 'hash', $2) RETURNING id::text`,
		email, admin).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func insertProject(t *testing.T, pool *pgxpool.Pool, owner string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO project (code, name, owner_id) VALUES ('shop', '门店', $1) RETURNING id::text`, owner).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertVersion(t *testing.T, pool *pgxpool.Pool, project string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO version (project_id, code) VALUES ($1, 'v1.0') RETURNING id::text`, project).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertRequirement(t *testing.T, pool *pgxpool.Pool, project, version string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 1, 'REQ-001', '收银') RETURNING id::text`, project, version).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func insertTask(t *testing.T, pool *pgxpool.Pool, version, requirement string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO task (version_id, phase, requirement_id, number, code, name)
		VALUES ($1, 'development', $2, 1, 'T1', '退货') RETURNING id::text`, version, requirement).Scan(&id)
	if err != nil {
		// A second task in the same requirement needs another number.
		err = pool.QueryRow(context.Background(), `
			INSERT INTO task (version_id, phase, requirement_id, number, code, name)
			VALUES ($1, 'development', $2, 2, 'T2', '退货') RETURNING id::text`, version, requirement).Scan(&id)
	}
	if err != nil {
		t.Fatal(err)
	}
	return id
}

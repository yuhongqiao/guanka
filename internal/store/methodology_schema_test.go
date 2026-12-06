package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"guanka/internal/store/storetest"
)

func TestMethodologySchema(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	userID := insertUser(t, pool, "ada@example.com", true)
	projectID := insertProject(t, pool, userID)
	versionID := insertVersion(t, pool, projectID)
	otherVersion := insertID(t, pool, `INSERT INTO version (project_id, code) VALUES ($1, 'v2.0') RETURNING id::text`, projectID)
	reqID := insertRequirement(t, pool, projectID, versionID)

	if _, err := pool.Exec(ctx, `
		INSERT INTO requirement (project_id, version_id, number, code, name, sort_order, story_points)
		VALUES ($1, NULL, 2, 'REQ-002', '还没排', 10, 3)`, projectID); err != nil {
		t.Fatalf("backlog requirement: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE requirement SET story_points = -1 WHERE id = $1`, reqID); err == nil {
		t.Fatal("negative story points were stored")
	} else {
		wantViolation(t, err, "23514", "requirement_story_points_check")
	}

	var sprintID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on, status)
		VALUES ($1, $2, 1, 'S1', '第一周', '2026-12-01', '2026-12-14', 'planning')
		RETURNING id::text`, projectID, versionID).Scan(&sprintID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on)
		VALUES ($1, $2, 2, 'S2', '第二周', '2026-12-15', '2026-12-28')`, projectID, versionID); err != nil {
		t.Fatalf("second planned sprint: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE sprint SET status = 'active' WHERE id = $1`, sprintID); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `UPDATE sprint SET status = 'active' WHERE code = 'S2' AND version_id = $1`, versionID)
	wantViolation(t, err, "23505", "sprint_one_active_key")
	if _, err := pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on, status)
		VALUES ($1, $2, 1, 'S1', '别的版本', '2026-12-01', '2026-12-07', 'active')`, projectID, otherVersion); err != nil {
		t.Fatalf("active sprint in another version: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on)
		VALUES ($1, $2, 3, 'S0', '坏编号', '2026-12-01', '2026-12-07')`, projectID, versionID)
	wantViolation(t, err, "23514", "sprint_code_check")
	_, err = pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on, status)
		VALUES ($1, $2, 3, 'S3', '状态不对', '2026-12-01', '2026-12-07', 'done')`, projectID, versionID)
	wantViolation(t, err, "23514", "sprint_status_check")
	_, err = pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on)
		VALUES ($1, $2, 3, 'S3', '日期反了', '2026-12-20', '2026-12-01')`, projectID, versionID)
	wantViolation(t, err, "23514", "sprint_dates_check")

	bank := insertID(t, pool, `INSERT INTO project (code, name, owner_id) VALUES ('bank', '银行', $1) RETURNING id::text`, userID)
	_, err = pool.Exec(ctx, `
		INSERT INTO sprint (project_id, version_id, number, code, name, starts_on, ends_on)
		VALUES ($1, $2, 8, 'S8', '跨项目', '2026-12-01', '2026-12-14')`, bank, versionID)
	wantViolation(t, err, "23503", "sprint_version_project_fkey")

	taskID := insertTask(t, pool, versionID, reqID)
	if _, err := pool.Exec(ctx, `UPDATE requirement SET version_id = $2 WHERE id = $1`, reqID, otherVersion); err != nil {
		t.Fatalf("move requirement: %v", err)
	}
	var moved string
	if err := pool.QueryRow(ctx, `SELECT version_id::text FROM task WHERE id = $1`, taskID).Scan(&moved); err != nil {
		t.Fatal(err)
	}
	if moved != otherVersion {
		t.Fatalf("task version = %s, want %s", moved, otherVersion)
	}
	if _, err := pool.Exec(ctx, `UPDATE requirement SET version_id = $2 WHERE id = $1`, reqID, versionID); err != nil {
		t.Fatalf("move requirement back: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE task SET sprint_id = $2 WHERE id = $1`, taskID, sprintID); err != nil {
		t.Fatalf("task in its version's sprint: %v", err)
	}
	var otherSprint string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM sprint WHERE version_id = $1`, otherVersion).Scan(&otherSprint); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE task SET sprint_id = $2 WHERE id = $1`, taskID, otherSprint)
	wantViolation(t, err, "23503", "task_sprint_version_fkey")
	_, err = pool.Exec(ctx, `UPDATE requirement SET version_id = $2 WHERE id = $1`, reqID, otherVersion)
	wantViolation(t, err, "23503", "task_sprint_version_fkey")
	_, err = pool.Exec(ctx, `UPDATE requirement SET version_id = NULL WHERE id = $1`, reqID)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23502" || pg.ColumnName != "version_id" {
		t.Fatalf("backlog with a task: %v", err)
	}

	var bugID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO bug (project_id, number, code, title, severity, reporter_kind, reporter_user_id, found_version_id, sprint_id)
		VALUES ($1, 1, 'BUG-1', '打不开', 3, 'human', $2, $3, $4) RETURNING id::text`,
		projectID, userID, versionID, sprintID).Scan(&bugID); err != nil {
		t.Fatalf("bug in its version's sprint: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE bug SET found_version_id = NULL WHERE id = $1`, bugID)
	wantViolation(t, err, "23514", "bug_sprint_needs_version_check")
	_, err = pool.Exec(ctx, `UPDATE bug SET found_version_id = $2 WHERE id = $1`, bugID, otherVersion)
	wantViolation(t, err, "23503", "bug_sprint_version_fkey")

	if _, err := pool.Exec(ctx, `
		INSERT INTO burndown_snapshot (version_id, day, remaining_tasks, remaining_hours)
		VALUES ($1, '2026-12-01', 4, 8)`, versionID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO burndown_snapshot (version_id, day, remaining_tasks)
		VALUES ($1, '2026-12-01', 3)`, versionID)
	wantViolation(t, err, "23505", "burndown_version_day_key")
	if _, err := pool.Exec(ctx, `
		INSERT INTO burndown_snapshot (sprint_id, day, remaining_tasks, remaining_hours)
		VALUES ($1, '2026-12-01', 2, 5)`, sprintID); err != nil {
		t.Fatalf("sprint snapshot: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO burndown_snapshot (sprint_id, day, remaining_tasks)
		VALUES ($1, '2026-12-01', 1)`, sprintID)
	wantViolation(t, err, "23505", "burndown_sprint_day_key")
	_, err = pool.Exec(ctx, `
		INSERT INTO burndown_snapshot (version_id, sprint_id, day, remaining_tasks)
		VALUES ($1, $2, '2026-12-02', 1)`, versionID, sprintID)
	wantViolation(t, err, "23514", "burndown_target_check")

	_, err = pool.Exec(ctx, `UPDATE project SET skipped_phases = '{development}' WHERE id = $1`, projectID)
	wantViolation(t, err, "23514", "project_skipped_phases_check")
	_, err = pool.Exec(ctx, `UPDATE project SET sprint_days = 0 WHERE id = $1`, projectID)
	wantViolation(t, err, "23514", "project_sprint_days_check")
	_, err = pool.Exec(ctx, `UPDATE project SET digest_at = '9am' WHERE id = $1`, projectID)
	wantViolation(t, err, "23514", "project_digest_at_check")
	_, err = pool.Exec(ctx, `UPDATE project SET review_remind_days = -1 WHERE id = $1`, projectID)
	wantViolation(t, err, "23514", "project_review_remind_check")
	if _, err := pool.Exec(ctx, `
		UPDATE project
		SET skipped_phases = '{prototype,design}', sprint_days = 7, digest_enabled = true, digest_at = '09:00', review_remind_days = 2
		WHERE id = $1`, projectID); err != nil {
		t.Fatalf("methodology settings: %v", err)
	}
}

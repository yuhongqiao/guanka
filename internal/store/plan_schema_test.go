package store_test

import (
	"context"
	"testing"

	"guanka/internal/store/storetest"
)

func TestPlanSchema(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	userID := insertUser(t, pool, "ada@example.com", true)
	projectID := insertProject(t, pool, userID)
	versionID := insertVersion(t, pool, projectID)

	lineID := insertID(t, pool, `
		INSERT INTO plan_line (project_id, version_id, position, name)
		VALUES ($1, $2, 1, '收银') RETURNING id::text`, projectID, versionID)
	_, err := pool.Exec(ctx, `
		INSERT INTO plan_line (project_id, version_id, position, name)
		VALUES ($1, $2, 2, ' 收银 ')`, projectID, versionID)
	wantViolation(t, err, "23505", "plan_line_name_key")

	taskID := insertID(t, pool, `
		INSERT INTO task (version_id, phase, number, code, name, line_id, line_position, starts_on, due_on)
		VALUES ($1, 'development', 1, 'T1', '开户', $2, 1, '2026-12-01', '2026-12-04')
		RETURNING id::text`, versionID, lineID)
	_, err = pool.Exec(ctx, `UPDATE task SET starts_on = '2026-12-01', due_on = NULL WHERE id = $1`, taskID)
	wantViolation(t, err, "23514", "task_starts_check")
	_, err = pool.Exec(ctx, `UPDATE task SET starts_on = '2026-12-08', due_on = '2026-12-04' WHERE id = $1`, taskID)
	wantViolation(t, err, "23514", "task_starts_check")
	_, err = pool.Exec(ctx, `UPDATE task SET line_id = NULL WHERE id = $1`, taskID)
	wantViolation(t, err, "23514", "task_line_pair_check")
	_, err = pool.Exec(ctx, `
		INSERT INTO task_dependency (task_id, predecessor_id, kind) VALUES ($1, $1, 'fs')`, taskID)
	wantViolation(t, err, "23514", "task_dependency_not_self")

	other := insertID(t, pool, `
		INSERT INTO task (version_id, phase, number, code, name)
		VALUES ($1, 'development', 2, 'T2', '对账') RETURNING id::text`, versionID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO task_dependency (task_id, predecessor_id, kind) VALUES ($1, $2, 'fs')`, taskID, other); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO task_dependency (task_id, predecessor_id, kind) VALUES ($1, $2, 'later')`, other, taskID)
	wantViolation(t, err, "23514", "task_dependency_kind_check")

	var seq int
	if err := pool.QueryRow(ctx, `
		UPDATE version SET milestone_seq = milestone_seq + 1 WHERE id = $1 RETURNING milestone_seq`, versionID).Scan(&seq); err != nil || seq != 1 {
		t.Fatalf("seq %d %v", seq, err)
	}
	milestoneID := insertID(t, pool, `
		INSERT INTO milestone (project_id, version_id, number, code, name, planned_on, original_on)
		VALUES ($1, $2, 1, 'M1', '功能冻结', '2026-12-04', '2026-12-04') RETURNING id::text`, projectID, versionID)
	if _, err := pool.Exec(ctx, `
		INSERT INTO milestone_task (milestone_id, task_id, version_id) VALUES ($1, $2, $3)`, milestoneID, taskID, versionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO plan_change (
			project_id, version_id, phase, old_planned, new_planned, reason, changed_by,
			kind, milestone_id, milestone_code, milestone_name
		) VALUES ($1, $2, '', '2026-12-04', '2026-12-11', '联调推迟', $3, 'milestone', $4, 'M1', '功能冻结')`,
		projectID, versionID, userID, milestoneID); err != nil {
		t.Fatalf("milestone change: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO plan_change (
			project_id, version_id, phase, old_planned, new_planned, reason, changed_by, kind, milestone_code
		) VALUES ($1, $2, '', '2026-12-04', '2026-12-11', '没编号', $3, 'milestone', '')`,
		projectID, versionID, userID)
	wantViolation(t, err, "23514", "plan_change_shape_check")

	if _, err := pool.Exec(ctx, `DELETE FROM plan_line WHERE id = $1`, lineID); err != nil {
		t.Fatal(err)
	}
	var lineIDLeft *string
	if err := pool.QueryRow(ctx, `SELECT line_id::text FROM task WHERE id = $1`, taskID).Scan(&lineIDLeft); err != nil {
		t.Fatal(err)
	}
	if lineIDLeft != nil {
		t.Fatalf("line survived delete: %s", *lineIDLeft)
	}
	var taskName string
	if err := pool.QueryRow(ctx, `SELECT name FROM task WHERE id = $1`, taskID).Scan(&taskName); err != nil || taskName != "开户" {
		t.Fatalf("task deleted with the line: %s %v", taskName, err)
	}
}

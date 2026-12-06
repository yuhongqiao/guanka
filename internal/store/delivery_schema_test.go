package store_test

import (
	"context"
	"testing"

	"guanka/internal/store/storetest"
)

func TestDeliverySchema(t *testing.T) {
	ctx := context.Background()
	pool := storetest.Pool(t)
	userID := insertUser(t, pool, "ada@example.com", true)
	projectID := insertProject(t, pool, userID)
	versionID := insertVersion(t, pool, projectID)
	reqID := insertRequirement(t, pool, projectID, versionID)
	bank := insertID(t, pool, `INSERT INTO project (code, name, owner_id) VALUES ('bank', '银行', $1) RETURNING id::text`, userID)
	bankVersion := insertID(t, pool, `INSERT INTO version (project_id, code) VALUES ($1, 'v1.0') RETURNING id::text`, bank)
	bankReq := insertID(t, pool, `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 1, 'REQ-001', '转账') RETURNING id::text`, bank, bankVersion)

	if _, err := pool.Exec(ctx, `
		UPDATE requirement
		SET source = 'chat', raised_by = '甲方', confirmed_by = 'Ada', confirm_via = '签字', confirmed_at = now()
		WHERE id = $1`, reqID); err != nil {
		t.Fatalf("requirement source: %v", err)
	}
	_, err := pool.Exec(ctx, `UPDATE requirement SET source = 'screenshot' WHERE id = $1`, reqID)
	wantViolation(t, err, "23514", "requirement_source_check")
	_, err = pool.Exec(ctx, `UPDATE requirement SET relation = 'supplement' WHERE id = $1`, reqID)
	wantViolation(t, err, "23514", "requirement_relation_check")
	_, err = pool.Exec(ctx, `UPDATE requirement SET related_requirement_id = id, relation = 'change' WHERE id = $1`, reqID)
	wantViolation(t, err, "23514", "requirement_not_self")
	_, err = pool.Exec(ctx, `
		UPDATE requirement SET related_requirement_id = $2, relation = 'supplement' WHERE id = $1`, reqID, bankReq)
	wantViolation(t, err, "23503", "requirement_related_project_fkey")
	other := insertID(t, pool, `
		INSERT INTO requirement (project_id, version_id, number, code, name)
		VALUES ($1, $2, 2, 'REQ-002', '退货') RETURNING id::text`, projectID, versionID)
	if _, err := pool.Exec(ctx, `
		UPDATE requirement SET related_requirement_id = $2, relation = 'supplement' WHERE id = $1`, reqID, other); err != nil {
		t.Fatalf("supplement link: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		UPDATE version_phase SET baseline_on = '2026-12-01', planned_on = '2026-12-08'
		WHERE version_id = $1 AND phase = 'development'`, versionID); err != nil {
		t.Fatalf("baseline: %v", err)
	}

	var depID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO dependency (project_id, name, party, contact, kind, needed)
		VALUES ($1, '银行渠道', '某银行', '张三', 'payment', '开测试账号')
		RETURNING id::text`, projectID).Scan(&depID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE dependency SET status = 'done' WHERE id = $1`, depID)
	wantViolation(t, err, "23514", "dependency_done_check")
	_, err = pool.Exec(ctx, `UPDATE dependency SET status = 'wont' WHERE id = $1`, depID)
	wantViolation(t, err, "23514", "dependency_wont_check")
	if _, err := pool.Exec(ctx, `UPDATE dependency SET status = 'done', verify_note = '联调通过' WHERE id = $1`, depID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO dependency_requirement (dependency_id, requirement_id, project_id)
		VALUES ($1, $2, $3)`, depID, reqID, projectID); err != nil {
		t.Fatalf("dependency link: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO dependency_requirement (dependency_id, requirement_id, project_id)
		VALUES ($1, $2, $3)`, depID, bankReq, bank)
	wantViolation(t, err, "23503", "dependency_requirement_dep_fkey")
	if _, err := pool.Exec(ctx, `
		INSERT INTO blocker (project_id, summary, dependency_id) VALUES ($1, '等银行', $2)`, projectID, depID); err != nil {
		t.Fatalf("blocker link: %v", err)
	}
	bankDep := insertID(t, pool, `
		INSERT INTO dependency (project_id, name, party, kind) VALUES ($1, '发票', '税局', 'invoice') RETURNING id::text`, bank)
	_, err = pool.Exec(ctx, `UPDATE blocker SET dependency_id = $2 WHERE project_id = $1`, projectID, bankDep)
	wantViolation(t, err, "23503", "blocker_dependency_project_fkey")

	var envID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO environment (project_id, name, purpose, url, deployed_version_id, deployed_commit)
		VALUES ($1, '测试', 'test', 'https://test.example', $2, 'abc')
		RETURNING id::text`, projectID, versionID).Scan(&envID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `
		UPDATE environment SET deployed_version_id = $2 WHERE id = $1`, envID, bankVersion)
	wantViolation(t, err, "23503", "environment_version_project_fkey")
	_, err = pool.Exec(ctx, `
		INSERT INTO environment (project_id, name, purpose) VALUES ($1, '测试', 'test')`, projectID)
	wantViolation(t, err, "23505", "environment_name_unique")

	agentID := insertID(t, pool, `
		INSERT INTO agent (project_id, name, kind, owner_id, token_hash)
		VALUES ($1, 'Claude', 'claude', $2, $3) RETURNING id::text`, projectID, userID, []byte("token"))
	var deployID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO deployment (project_id, environment_id, version_id, commit_ref, actor_kind, actor_agent_id, result)
		VALUES ($1, $2, $3, 'abc', 'agent', $4, 'success') RETURNING id::text`,
		projectID, envID, versionID, agentID).Scan(&deployID); err != nil {
		t.Fatalf("deployment: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE deployment SET result = 'maybe' WHERE id = $1`, deployID)
	wantViolation(t, err, "23514", "deployment_result_check")
	_, err = pool.Exec(ctx, `UPDATE deployment SET actor_kind = 'human', actor_user_id = NULL WHERE id = $1`, deployID)
	wantViolation(t, err, "23514", "deployment_actor_check")
	if _, err := pool.Exec(ctx, `
		INSERT INTO deployment_requirement (deployment_id, requirement_id, project_id)
		VALUES ($1, $2, $3)`, deployID, reqID, projectID); err != nil {
		t.Fatalf("deployment link: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO deployment_requirement (deployment_id, requirement_id, project_id)
		VALUES ($1, $2, $3)`, deployID, bankReq, projectID)
	wantViolation(t, err, "23503", "deployment_requirement_req_fkey")

	var credID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO credential (project_id, environment_id, name, kind, purpose, allow_ai, secret)
		VALUES ($1, $2, '测试账号', 'password', 'test', true, $3) RETURNING id::text`,
		projectID, envID, []byte("cipher")).Scan(&credID); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `UPDATE credential SET purpose = 'production' WHERE id = $1`, credID)
	wantViolation(t, err, "23514", "credential_ai_check")
	_, err = pool.Exec(ctx, `UPDATE credential SET environment_id = NULL, dependency_id = NULL WHERE id = $1`, credID)
	wantViolation(t, err, "23514", "credential_parent_check")
	_, err = pool.Exec(ctx, `UPDATE credential SET secret = '' WHERE id = $1`, credID)
	wantViolation(t, err, "23514", "credential_payload_check")
	if _, err := pool.Exec(ctx, `
		UPDATE credential SET purpose = 'production', allow_ai = false, secret = '', file_name = 'cert.pem', file_hash = 'abc'
		WHERE id = $1`, credID); err != nil {
		t.Fatalf("certificate credential: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO credential (project_id, dependency_id, name, kind, purpose, secret)
		VALUES ($1, $2, '别人的', 'key', 'test', $3)`, projectID, bankDep, []byte("x"))
	wantViolation(t, err, "23503", "credential_dependency_project_fkey")
	if _, err := pool.Exec(ctx, `
		INSERT INTO credential_grant (credential_id, user_id) VALUES ($1, $2)`, credID, userID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
		VALUES ($1, $2, 'development', '2026-12-01', '2026-12-15', '银行联调推迟', $3)`,
		projectID, versionID, userID); err != nil {
		t.Fatalf("plan change: %v", err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
		VALUES ($1, $2, 'development', '2026-12-01', '2026-12-01', '没改', $3)`, projectID, versionID, userID)
	wantViolation(t, err, "23514", "plan_change_shape_check")
	_, err = pool.Exec(ctx, `
		INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
		VALUES ($1, $2, 'development', NULL, '2026-12-20', '   ', $3)`, projectID, versionID, userID)
	wantViolation(t, err, "23514", "plan_change_reason_check")
	_, err = pool.Exec(ctx, `
		INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by)
		VALUES ($1, $2, 'development', NULL, '2026-12-20', '跨项目', $3)`, bank, versionID, userID)
	wantViolation(t, err, "23503", "plan_change_version_project_fkey")
	_, err = pool.Exec(ctx, `
		INSERT INTO plan_change (project_id, version_id, phase, old_planned, new_planned, reason, changed_by, from_kind)
		VALUES ($1, $2, 'development', '2026-12-01', '2026-12-15', '来源不对', $3, 'later')`,
		projectID, versionID, userID)
	wantViolation(t, err, "23514", "plan_change_from_kind_check")
}

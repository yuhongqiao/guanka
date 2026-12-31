package app

import (
	"context"
	"testing"
)

func TestRetestLifecycle(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "商店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v1.0", Scope: "初版"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"退货", "开单"} {
		r, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: name, Version: "v1.0"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = svc.CreateCase(ctx, admin, "shop", CaseInput{Requirement: r.Code, Title: name, Steps: []CaseStep{{Action: "打开", Expected: "可用"}}}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(filter string, n int) {
		t.Helper()
		p, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Retest: filter, Limit: 1})
		if err != nil || p.Total != n || (n == 1 && (len(p.Items) != 1 || p.Items[0].Code != "C-1" || p.Items[0].Retest == nil)) {
			t.Fatalf("%s: %+v %v", filter, p, err)
		}
	}
	if _, err := svc.UpdateRequirement(ctx, admin, "shop", "REQ-001", RequirementInput{Priority: "high"}); err != nil {
		t.Fatal(err)
	}
	check("all", 0)
	if _, err := svc.UpdateRequirement(ctx, admin, "shop", "REQ-001", RequirementInput{Acceptance: strPtr("退款到账")}); err != nil {
		t.Fatal(err)
	}
	check("change", 1)
	reqs, err := svc.ListRequirements(ctx, admin, "shop", RequirementFilter{Overview: true})
	if err != nil || len(reqs.Items) != 2 {
		t.Fatal(err)
	}
	for _, r := range reqs.Items {
		if (r.Code == "REQ-001") != (r.ChangeSource == "REQ-001") {
			t.Fatal(r.Code, r.ChangeSource)
		}
	}
	run, err := svc.CreateRunWithCases(ctx, admin, "shop", RunInput{Name: "回归", Version: "v1.0", OwnerID: admin.UserID.String()}, AddCasesInput{Cases: []string{"C-1"}})
	if err != nil || len(run.Cases) != 1 || run.Cases[0].Retest == nil {
		t.Fatal(run, err)
	}
	result := func(s string) {
		t.Helper()
		if _, err := svc.RecordResults(ctx, admin, "shop", run.Code, []ResultInput{{Case: "C-1", Result: s, Actual: "核验"}}); err != nil {
			t.Fatal(err)
		}
	}
	result("pass")
	check("all", 0)
	other, err := svc.CreateCase(ctx, admin, "shop", CaseInput{Requirement: "REQ-001", Title: "退货明细", Steps: []CaseStep{{Action: "查询", Expected: "显示明细"}}})
	if err != nil {
		t.Fatal(err)
	}
	check("change", 0)
	b, err := svc.ReportBug(ctx, admin, "shop", BugInput{Title: "多退", Requirement: "REQ-001", Severity: 2})
	if err != nil {
		t.Fatal(err)
	}
	check("waiting", 2)
	check("regression", 0)
	b, err = svc.ResolveBug(ctx, admin, "shop", b.Code, BugResolution{Resolution: "fixed"}, b.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	check("waiting", 0)
	check("regression", 2)
	if err = svc.SetBugDeleted(ctx, admin, "shop", b.Code, b.RowVersion, true); err != nil {
		t.Fatal(err)
	}
	check("regression", 0)
	if err = svc.SetBugDeleted(ctx, admin, "shop", b.Code, b.RowVersion+1, false); err != nil {
		t.Fatal(err)
	}
	check("regression", 2)
	child, err := svc.RegisterRequirement(ctx, admin, "shop", RequirementInput{Name: "更改退货", Version: "v1.0", Related: strPtr("REQ-001"), Relation: strPtr("change"), AffectedDocs: []string{"requirements"}, AffectedDocsSet: true})
	if err != nil {
		t.Fatal(err)
	}
	result("blocked")
	check("change", 2)
	check("regression", 2)
	item, err := svc.GetCase(ctx, admin, "shop", "C-1")
	if err != nil || item.Retest == nil || item.Retest.Change != child.Code || len(item.Retest.Regression) != 1 || item.Retest.Regression[0] != b.Code {
		t.Fatal(item.Retest, err)
	}
	if _, err := svc.CreateVersion(ctx, admin, "shop", VersionInput{Code: "v2.0"}); err != nil {
		t.Fatal(err)
	}
	next, err := svc.CreateRunWithCases(ctx, admin, "shop", RunInput{Name: "下一版", Version: "v2.0", OwnerID: admin.UserID.String()}, AddCasesInput{Cases: []string{"C-1"}})
	if err != nil || len(next.Cases) != 1 || next.Cases[0].Retest != nil {
		t.Fatal(next, err)
	}
	if _, err = svc.RecordResults(ctx, admin, "shop", next.Code, []ResultInput{{Case: "C-1", Result: "pass"}}); err != nil {
		t.Fatal(err)
	}
	check("all", 2)
	result("pass")
	left, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Retest: "all"})
	if err != nil || left.Total != 1 || len(left.Items) != 1 || left.Items[0].Code != other.Code {
		t.Fatal(left, err)
	}
	if _, err := svc.ListCases(ctx, admin, "shop", CaseFilter{Retest: "bad"}); err == nil {
		t.Fatal("invalid filter accepted")
	}
}

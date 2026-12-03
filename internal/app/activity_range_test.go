package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestActivityDateRangeIncludesBothEnds(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	zone := time.FixedZone("CST", 8*3600)
	svc.SetNow(func() time.Time { return time.Date(2026, 12, 3, 12, 0, 0, 0, zone) })
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateUser(ctx, admin, "ning@example.com", "周宁", otherPass, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUser(ctx, admin, "lin@example.com", "林夏", otherPass, false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "ning@example.com", "developer"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddMember(ctx, admin, "shop", "lin@example.com", "tester"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, `UPDATE activity SET created_at = $1`, time.Date(2020, 1, 1, 0, 0, 0, 0, zone)); err != nil {
		t.Fatal(err)
	}
	stamp := func(label string, at time.Time) {
		t.Helper()
		tag, err := svc.pool.Exec(ctx, `UPDATE activity SET created_at = $1 WHERE detail->>'label' = $2`, at, label)
		if err != nil {
			t.Fatal(err)
		}
		if tag.RowsAffected() != 1 {
			t.Fatalf("%s updated %d rows", label, tag.RowsAffected())
		}
	}
	stamp("shop", time.Date(2026, 12, 1, 0, 0, 0, 0, zone))
	stamp("ada", time.Date(2026, 12, 1, 23, 59, 59, 0, zone))
	stamp("周宁", time.Date(2026, 11, 30, 23, 59, 59, 0, zone))
	stamp("林夏", time.Date(2026, 12, 2, 0, 0, 0, 0, zone))

	check := func(filter ActivityFilter, want []string, absent []string) {
		t.Helper()
		project, err := svc.ListActivity(ctx, admin, "shop", filter)
		if err != nil {
			t.Fatal(err)
		}
		company, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{From: filter.From, To: filter.To, Limit: filter.Limit})
		if err != nil {
			t.Fatal(err)
		}
		if project.Items == nil || company.Items == nil {
			t.Fatalf("nil items project=%v company=%v", project.Items, company.Items)
		}
		gotProject := map[string]bool{}
		for _, item := range project.Items {
			gotProject[item.Label] = true
		}
		gotCompany := map[string]bool{}
		for _, item := range company.Items {
			gotCompany[item.Label] = true
		}
		for _, label := range want {
			if !gotProject[label] || !gotCompany[label] {
				t.Fatalf("from=%q to=%q missing %s project=%v company=%v", filter.From, filter.To, label, gotProject, gotCompany)
			}
		}
		for _, label := range absent {
			if gotProject[label] || gotCompany[label] {
				t.Fatalf("from=%q to=%q still has %s project=%v company=%v", filter.From, filter.To, label, gotProject, gotCompany)
			}
		}
		if len(project.Items) != project.Total {
			t.Fatalf("project total %d items %d", project.Total, len(project.Items))
		}
	}
	check(ActivityFilter{From: "2026-12-01", Limit: 50}, []string{"shop", "ada", "林夏"}, []string{"周宁"})
	check(ActivityFilter{To: "2026-12-01", Limit: 50}, []string{"shop", "ada", "周宁"}, []string{"林夏"})
	check(ActivityFilter{From: "2026-12-01", To: "2026-12-01", Limit: 50}, []string{"shop", "ada"}, []string{"周宁", "林夏"})

	empty, err := svc.ListActivity(ctx, admin, "shop", ActivityFilter{From: "2026-12-02", To: "2026-12-01", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || len(empty.Items) != 0 || empty.Items == nil {
		t.Fatalf("from after to %+v", empty)
	}
	companyEmpty, err := svc.ListCompanyActivity(ctx, admin, CompanyFilter{From: "2026-12-02", To: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if companyEmpty.Total != 0 || len(companyEmpty.Items) != 0 || companyEmpty.Items == nil {
		t.Fatalf("company from after to %+v", companyEmpty)
	}

	_, err = svc.ListActivity(ctx, admin, "shop", ActivityFilter{From: "2026/12/01"})
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0].Location != "query.from" {
		t.Fatalf("bad from: %v", err)
	}
	_, err = svc.ListCompanyActivity(ctx, admin, CompanyFilter{To: "yesterday"})
	invalid = nil
	if !errors.As(err, &invalid) || len(invalid.Fields) != 1 || invalid.Fields[0].Location != "query.to" {
		t.Fatalf("bad to: %v", err)
	}
}

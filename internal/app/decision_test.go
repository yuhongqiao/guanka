package app

import (
	"context"
	"testing"
)

func TestDecisionListQuery(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	admin := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, admin, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddDecision(ctx, admin, "shop", DecisionInput{Summary: "先做退货", Reason: "老板定的"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddDecision(ctx, admin, "shop", DecisionInput{Summary: "接口下周再接", Reason: "对方没排期"}); err != nil {
		t.Fatal(err)
	}
	found, err := svc.ListDecisions(ctx, admin, "shop", "退货", 20, 0)
	if err != nil || found.Total != 1 || len(found.Items) != 1 || found.Items[0].Summary != "先做退货" {
		t.Fatalf("query %+v %v", found, err)
	}
	all, err := svc.ListDecisions(ctx, admin, "shop", "", 1, 0)
	if err != nil || all.Total != 2 || len(all.Items) != 1 {
		t.Fatalf("page %+v %v", all, err)
	}
}

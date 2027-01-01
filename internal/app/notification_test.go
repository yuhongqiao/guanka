package app

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"guanka/internal/store/storedb"
)

func TestInboxDelivery(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	project, err := svc.CreateProject(ctx, manager, "shop", "门店")
	if err != nil {
		t.Fatal(err)
	}
	qa := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	dev := Human(mustUser(t, svc, manager, "dev@example.com", "开发", "developer").ID, SourceWeb)
	updates, stop, err := svc.WatchInbox(dev)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	check := func(who Actor, event string, unread int64) Inbox {
		t.Helper()
		in, err := svc.Notifications(ctx, who, true, 1, 0)
		if err != nil || in.Unread != unread || in.More != (unread > 1) || len(in.Items) != min(1, int(unread)) || unread > 0 && in.Items[0].Event != event {
			t.Fatalf("want %d %s, got %+v %v", unread, event, in, err)
		}
		return in
	}
	err = svc.tx(ctx, nil, func(q *storedb.Queries) error {
		if err := svc.deliver(ctx, q, manager, project.ID, "task.assigned", "test", "tasks", assigned(&dev.UserID, nil)); err != nil {
			return err
		}
		return ErrConflict
	})
	if !errors.Is(err, ErrConflict) || len(updates) != 0 {
		t.Fatalf("rollback: %v, signals %d", err, len(updates))
	}
	check(dev, "", 0)
	bug, err := svc.ReportBug(ctx, qa, "shop", BugInput{Title: "打不开", Steps: "private", Severity: 2, Priority: 1, Kind: "code", UserID: &dev.UserID})
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || !<-updates {
		t.Fatal("missing arrival")
	}
	check(qa, "", 0)
	item := check(dev, "bug.assigned", 1).Items[0]
	if item.Link != "/projects/shop/bugs/BUG-1" || item.Title != "BUG-1 打不开" {
		t.Fatalf("%+v", item)
	}
	if err := svc.ReadNotifications(ctx, manager, &item.ID); err != nil {
		t.Fatal(err)
	}
	check(dev, "bug.assigned", 1)
	if _, err := svc.AddComment(ctx, qa, "shop", CommentInput{Target: "bug:" + bug.Code, Body: "@开发 @开发 @测试 secret"}); err != nil {
		t.Fatal(err)
	}
	check(qa, "", 0)
	if got := check(dev, "comment.mentioned", 2).Items[0]; got.Title != item.Title || got.Link != item.Link {
		t.Fatal(got)
	}
	if _, err := svc.ResolveBug(ctx, dev, "shop", bug.Code, BugResolution{Resolution: "fixed"}, bug.RowVersion); err != nil {
		t.Fatal(err)
	}
	check(qa, "bug.resolved", 1)
	if err := svc.ReadNotifications(ctx, dev, &item.ID); err != nil {
		t.Fatal(err)
	}
	check(dev, "comment.mentioned", 1)
	if _, err := svc.pool.Exec(ctx, "UPDATE member SET status='disabled' WHERE user_id=$1", dev.UserID); err != nil {
		t.Fatal(err)
	}
	check(dev, "", 0)
	if err := svc.ReadNotifications(ctx, dev, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pool.Exec(ctx, "UPDATE member SET status='active' WHERE user_id=$1", dev.UserID); err != nil {
		t.Fatal(err)
	}
	check(dev, "comment.mentioned", 1)
	agent := Actor{Kind: KindAgent, AgentID: uuid.New()}
	if _, err := svc.Notifications(ctx, agent, false, 20, 0); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
	if err := svc.ReadNotifications(ctx, agent, nil); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal(err)
	}
}

func TestDeskRefreshOnProductReturn(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	project, err := svc.CreateProject(ctx, manager, "shop", "门店")
	if err != nil {
		t.Fatal(err)
	}
	qa := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	dev := Human(mustUser(t, svc, manager, "dev@example.com", "开发", "developer").ID, SourceWeb)
	updates, stop, err := svc.WatchInbox(manager)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	before := storedb.Requirement{Code: "REQ-001", Name: "对账", ProjectID: project.ID, Handoff: "verified",
		DeveloperID: &dev.UserID, TesterID: &qa.UserID, ProductID: &manager.UserID}
	after := before
	after.Handoff = "returned"
	if err := svc.tx(ctx, nil, func(q *storedb.Queries) error {
		return svc.notifyHandoff(ctx, q, manager, before, after, "return")
	}); err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || <-updates {
		t.Fatal("product owner's other tabs should refresh without a notification")
	}
}

func TestDeskRefreshOnPartialRollback(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	qa := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	bug, err := svc.ReportBug(ctx, qa, "shop", BugInput{Title: "打不开", Severity: 2, Priority: 1, Kind: "code"})
	if err != nil {
		t.Fatal(err)
	}
	fix, err := svc.ResolveBug(ctx, manager, "shop", bug.Code, BugResolution{Resolution: "fixed"}, bug.RowVersion)
	if err != nil {
		t.Fatal(err)
	}
	var first uuid.UUID
	updates, stop, err := svc.WatchInbox(qa)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for i, name := range []string{"QA", "UAT", ""} {
		result, id := "rolled_back", first
		if name != "" {
			env, err := svc.CreateEnvironment(ctx, manager, "shop", EnvironmentInput{Name: name, Purpose: "test"})
			if err != nil {
				t.Fatal(err)
			}
			id, result = env.ID, "success"
			if i == 0 {
				first = id
			}
		}
		if _, err := svc.RecordDeployment(ctx, manager, "shop", DeploymentInput{
			EnvironmentID: id, Result: result, Bugs: []BugChange{{Code: bug.Code, RowVersion: fix.RowVersion + i}},
		}); err != nil {
			t.Fatal(err)
		}
		if len(updates) != 1 || <-updates != (i == 0) {
			t.Errorf("step %d: expected one refresh and an alert only on the first release", i)
		}
	}
}

func TestInboxSignalKeepsArrivals(t *testing.T) {
	svc := &Service{}
	user := Human(uuid.New(), SourceWeb)
	updates, stop, err := svc.WatchInbox(user)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, arrived := range []bool{false, true, false} {
		svc.inbox.publish(map[uuid.UUID]bool{user.UserID: arrived})
	}
	if len(updates) != 1 || !<-updates {
		t.Fatal("read receipt suppressed a new arrival")
	}
}

func TestInboxHidesTrashedItemsUntilRestored(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	dev := Human(mustUser(t, svc, manager, "dev@example.com", "开发", "developer").ID, SourceWeb)
	bug, err := svc.ReportBug(ctx, manager, "shop", BugInput{Title: "打不开", Severity: 2, Priority: 1, Kind: "code", UserID: &dev.UserID})
	if err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, manager, "shop", RequirementInput{Name: "退货", Pool: true, Team: TeamInput{DeveloperID: strPtr(dev.UserID.String())}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		got, err := svc.Notifications(ctx, dev, false, 20, 0)
		if err != nil || len(got.Items) != want || int(got.Unread) != want {
			t.Fatalf("want %d: %+v %v", want, got, err)
		}
	}
	check(2)
	updates, stop, err := svc.WatchInbox(dev)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := svc.SetBugDeleted(ctx, manager, "shop", bug.Code, bug.RowVersion, true); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err := svc.ChangeRequirementLifecycle(ctx, manager, "shop", req.Code, RequirementLifecycleChange{Action: "delete", RowVersion: req.RowVersion, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	check(0)
	if err := svc.ReadNotifications(ctx, dev, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetBugDeleted(ctx, manager, "shop", bug.Code, bug.RowVersion+1, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeRequirementLifecycle(ctx, manager, "shop", req.Code, RequirementLifecycleChange{Action: "restore", RowVersion: req.RowVersion + 1}); err != nil {
		t.Fatal(err)
	}
	check(2)
	if len(updates) != 1 || <-updates {
		t.Fatal("visibility changes must refresh silently")
	}
}

func TestInboxReviewAndHandoff(t *testing.T) {
	svc := newTestService(t)
	ctx := t.Context()
	manager := bootAdmin(t, svc)
	if _, err := svc.CreateProject(ctx, manager, "shop", "门店"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateVersion(ctx, manager, "shop", VersionInput{Code: "v1.0"}); err != nil {
		t.Fatal(err)
	}
	qa := Human(mustUser(t, svc, manager, "qa@example.com", "测试", "tester").ID, SourceWeb)
	if _, err := svc.UpdatePhaseConfig(ctx, manager, "shop", "requirement", "all", []string{gateText}, []uuid.UUID{qa.UserID}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RegisterRequirement(ctx, manager, "shop", RequirementInput{Name: "退货", Team: TeamInput{TesterID: strPtr(qa.UserID.String())}})
	if err != nil {
		t.Fatal(err)
	}
	review, err := svc.RequestReview(ctx, manager, "shop", ReviewRequest{Version: "v1.0", Phase: "requirement", Items: []ReviewRequestItem{{Requirement: req.Code, Links: []string{"https://example.com/test"}}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Notifications(ctx, qa, false, 20, 0)
	if err != nil || len(got.Items) != 2 || got.Items[0].Event != "review.requested" || got.Items[1].Event != "requirement.assigned" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := svc.Vote(ctx, qa, "shop", review.ID, VoteInput{Conclusion: "pass", Checks: []Check{{Text: gateText, Result: "pass"}}}); err != nil {
		t.Fatal(err)
	}
	got, err = svc.Notifications(ctx, manager, false, 20, 0)
	if err != nil || len(got.Items) != 1 || got.Items[0].Event != "review.concluded" {
		t.Fatalf("%+v %v", got, err)
	}
}

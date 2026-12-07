package domain

import (
	"strings"
	"testing"
	"time"
)

func day(value string) *time.Time {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func TestCleanLineName(t *testing.T) {
	cases := []struct {
		in     string
		want   string
		code   RuleCode
		sameAs string
		same   bool
	}{
		{in: " 收银 ", want: "收银", sameAs: "收银", same: true},
		{in: "收银", want: "收银", sameAs: " 收银 ", same: true},
		{in: "收银", want: "收银", sameAs: "收银 ", same: true},
		{in: "收银", want: "收银", sameAs: "支付", same: false},
		{in: "Pay", want: "Pay", sameAs: " pay ", same: true},
		{in: "   ", code: CodeStatusNotAllowed},
		{in: "", code: CodeStatusNotAllowed},
	}
	for _, tc := range cases {
		got, v := CleanLineName(tc.in)
		if codeOf(v) != tc.code {
			t.Errorf("CleanLineName(%q) code %s", tc.in, codeOf(v))
		}
		if tc.code == "" && got != tc.want {
			t.Errorf("CleanLineName(%q) = %q", tc.in, got)
		}
		if tc.code == "" && SameLineName(tc.in, tc.sameAs) != tc.same {
			t.Errorf("SameLineName(%q, %q) = %v", tc.in, tc.sameAs, !tc.same)
		}
	}
	if LineColor(1) != 0 || LineColor(8) != 7 || LineColor(9) != 0 {
		t.Fatal("color index")
	}
}

func TestApplyTaskDates(t *testing.T) {
	start := day("2026-12-01")
	due := day("2026-12-04")
	later := day("2026-12-08")
	cases := []struct {
		name       string
		start, due *time.Time
		change     DateChange
		wantStart  bool
		wantDue    bool
		code       RuleCode
	}{
		{name: "due only", due: due, change: DateChange{}, wantDue: true},
		{name: "both", start: start, due: due, change: DateChange{}, wantStart: true, wantDue: true},
		{name: "start without due", change: DateChange{Start: start}, code: CodeStatusNotAllowed},
		{name: "start after due", change: DateChange{Start: later, Due: due}, code: CodeStatusNotAllowed},
		{name: "clear due clears start", start: start, due: due, change: DateChange{ClearDue: true}},
		{name: "clear start keeps due", start: start, due: due, change: DateChange{ClearStart: true}, wantDue: true},
	}
	for _, tc := range cases {
		gotStart, gotDue, v := ApplyTaskDates(tc.start, tc.due, tc.change)
		if codeOf(v) != tc.code {
			t.Errorf("%s code %s (%v)", tc.name, codeOf(v), v)
		}
		if tc.code != "" {
			continue
		}
		if (gotStart != nil) != tc.wantStart || (gotDue != nil) != tc.wantDue {
			t.Errorf("%s start %v due %v", tc.name, gotStart != nil, gotDue != nil)
		}
	}
}

func TestParseWBS(t *testing.T) {
	cases := []struct {
		in       string
		line     int
		position int
		ok       bool
	}{
		{in: "2.10", line: 2, position: 10, ok: true},
		{in: "2.1", line: 2, position: 1, ok: true},
		{in: " 2.1 ", line: 2, position: 1, ok: true},
		{in: "2"},
		{in: "2.1.1"},
		{in: "2.01"},
		{in: "02.1"},
		{in: "a.1"},
		{in: "2.0"},
	}
	for _, tc := range cases {
		line, position, ok := ParseWBS(tc.in)
		if ok != tc.ok || line != tc.line || position != tc.position {
			t.Errorf("ParseWBS(%q) = %d %d %v", tc.in, line, position, ok)
		}
	}
	if FormatWBS(2, 10) != "2.10" {
		t.Fatal(FormatWBS(2, 10))
	}
}

func TestParsePredecessors(t *testing.T) {
	cases := []struct {
		in   string
		want string
		code RuleCode
	}{
		{in: "2.1 FS；2.2 SS", want: "2.1 FS;2.2 SS"},
		{in: "2.1 fs, 2.2 ss", want: "2.1 FS;2.2 SS"},
		{in: "2.1、2.2", want: "2.1 FS;2.2 FS"},
		{in: "v1.0/T3 SS", want: "v1.0/T3 SS"},
		{in: "  ", want: ""},
		{in: "2.1 XX", code: CodeStatusNotAllowed},
	}
	for _, tc := range cases {
		got, v := ParsePredecessors(tc.in)
		if codeOf(v) != tc.code {
			t.Errorf("parse %q code %s", tc.in, codeOf(v))
		}
		if tc.code == "" && FormatPredecessors(got) != tc.want {
			t.Errorf("parse %q = %q", tc.in, FormatPredecessors(got))
		}
	}
}

func TestFindCycle(t *testing.T) {
	label := func(id string) string { return id }
	if v := FindCycle([]DepEdge{{Task: "2.1", Pred: "2.1"}}, label); v == nil || !strings.Contains(v.Message, "itself") {
		t.Fatalf("self: %v", v)
	}
	if v := FindCycle([]DepEdge{{Task: "2.1", Pred: "2.3"}, {Task: "2.1", Pred: "2.3"}}, label); v == nil || !strings.Contains(v.Message, "twice") {
		t.Fatalf("duplicate: %v", v)
	}
	v := FindCycle([]DepEdge{{Task: "2.1", Pred: "2.3"}, {Task: "2.3", Pred: "2.1"}}, label)
	if v == nil || v.Code != CodePlanCycle || v.Message != "2.1 → 2.3 → 2.1" {
		t.Fatalf("cycle: %v", v)
	}
	if v := FindCycle([]DepEdge{{Task: "2.1", Pred: "2.2"}, {Task: "2.2", Pred: "2.3"}}, label); v != nil {
		t.Fatalf("chain: %v", v)
	}
	mixed := FindCycle([]DepEdge{
		{Task: "a", Pred: "b"},
		{Task: "b", Pred: "a"},
	}, func(id string) string {
		if id == "a" {
			return "2.1"
		}
		return "2.3"
	})
	if mixed == nil || mixed.Code != CodePlanCycle || mixed.Message != "2.1 → 2.3 → 2.1" {
		t.Fatalf("labeled cycle: %v", mixed)
	}
}

func TestScheduleWarningsDoNotUseMissingDates(t *testing.T) {
	task := WarningTask{Status: TaskStatusInProgress, Start: day("2026-11-27")}
	conflicts, unfinished := ScheduleWarnings(task, []WarningPred{
		{Label: "2.1", Kind: "fs", Status: TaskStatusNotStarted, Due: day("2026-11-30")},
		{Label: "2.2", Kind: "ss", Status: TaskStatusPassed, Start: day("2026-11-28")},
		{Label: "2.4", Kind: "fs", Status: TaskStatusCancelled, Due: day("2026-11-01")},
		{Label: "2.5", Kind: "fs", Status: TaskStatusNotStarted},
		{Label: "2.6", Kind: "FS", Status: TaskStatusPendingReview, Due: day("2026-11-20")},
	})
	if len(conflicts) != 2 || conflicts[0] != "前置 2.1 的截止日期是 11-30，这里 11-27 就开始了" {
		t.Fatalf("conflicts %v", conflicts)
	}
	if conflicts[1] != "前置 2.2 的开始日期是 11-28，这里 11-27 就开始了" {
		t.Fatalf("ss conflict %v", conflicts)
	}
	if len(unfinished) != 2 || unfinished[0] != "前置 2.1 还没完成" || unfinished[1] != "前置 2.5 还没完成" {
		t.Fatalf("unfinished %v", unfinished)
	}
	waiting := WarningTask{Status: TaskStatusNotStarted, Start: day("2026-11-27")}
	_, quiet := ScheduleWarnings(waiting, []WarningPred{{Label: "2.1", Kind: "fs", Status: TaskStatusNotStarted, Due: day("2026-11-20")}})
	if len(quiet) != 0 {
		t.Fatalf("a task that has not started is not warned: %v", quiet)
	}
	ok, _ := ScheduleWarnings(task, []WarningPred{{Label: "2.1", Kind: "fs", Status: TaskStatusPassed, Due: day("2026-11-20")}})
	if len(ok) != 0 {
		t.Fatalf("an earlier due date is not a conflict: %v", ok)
	}
}

func TestWorkdaysAndOverdueDays(t *testing.T) {
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	if monday.Weekday() != time.Monday {
		t.Fatal(monday.Weekday())
	}
	friday := monday.AddDate(0, 0, 4)
	saturday := monday.AddDate(0, 0, 5)
	sunday := monday.AddDate(0, 0, 6)
	if Workdays(&monday, &friday) != 5 || Workdays(&monday, &monday) != 1 || Workdays(&saturday, &sunday) != 0 {
		t.Fatalf("weekdays %d %d %d", Workdays(&monday, &friday), Workdays(&monday, &monday), Workdays(&saturday, &sunday))
	}
	if Workdays(nil, &friday) != 0 || Workdays(&friday, &monday) != 0 {
		t.Fatal("missing or reversed")
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Date(2026, 3, 6, 0, 0, 0, 0, loc)
	after := time.Date(2026, 3, 9, 0, 0, 0, 0, loc)
	if Workdays(&before, &after) != 2 {
		t.Fatalf("dst weekdays %d", Workdays(&before, &after))
	}
	if daysBetween(calendarDay(before), calendarDay(after)) != 3 {
		t.Fatal("dst calendar days")
	}
	today := monday
	due := monday.AddDate(0, 0, -1)
	if TaskOverdueDays(&due, TaskStatusNotStarted, today) != 1 {
		t.Fatal("next day is 1")
	}
	if TaskOverdueDays(&monday, TaskStatusInProgress, today) != 0 {
		t.Fatal("today is not overdue")
	}
	if TaskOverdueDays(&due, TaskStatusPassed, today) != 0 || TaskOverdueDays(&due, TaskStatusPendingReview, today) != 0 || TaskOverdueDays(&due, TaskStatusCancelled, today) != 0 {
		t.Fatal("finished tasks are not overdue")
	}
	if MilestoneOverdueDays(due, false, today) != 1 || MilestoneOverdueDays(due, true, today) != 0 || DaysUntil(monday, today) != 0 {
		t.Fatal("milestone days")
	}
	if DaysUntil(friday, today) != 4 {
		t.Fatalf("days until %d", DaysUntil(friday, today))
	}
}

func TestSummarizeProgress(t *testing.T) {
	today := *day("2026-12-07")
	items := []ProgressInput{
		{Line: "收银", Status: TaskStatusPassed, Start: day("2026-11-24"), Due: day("2026-11-28")},
		{Line: "收银", Status: TaskStatusPendingReview, Start: day("2026-11-25"), Due: day("2026-12-02")},
		{Line: "收银", Status: TaskStatusInProgress, Start: day("2026-12-01"), Due: day("2026-12-04")},
		{Line: "支付", Status: TaskStatusPassed, Start: day("2026-11-26"), Due: day("2026-12-03")},
		{Line: "支付", Status: TaskStatusInProgress, Start: day("2026-12-01"), Due: day("2026-12-09")},
		{Line: "支付", Status: TaskStatusNotStarted, Start: day("2026-12-08"), Due: day("2026-12-10")},
		{Line: "支付", Status: TaskStatusCancelled, Start: day("2026-11-20"), Due: day("2026-11-30")},
		{Line: "验收", Status: TaskStatusInProgress, Start: day("2026-12-04"), Due: day("2026-12-05")},
		{Status: TaskStatusNotStarted},
	}
	total := Summarize(items, today)
	if total.Done != 3 || total.Total != 7 || total.Percent != 42 || total.DueCount != 5 || total.Overdue != 2 {
		t.Fatalf("total %+v", total)
	}
	if total.Start != "2026-11-24" || total.End != "2026-12-10" {
		t.Fatalf("range %+v", total)
	}
	line1 := SummarizeLine(items, "收银", today)
	if line1.Done != 2 || line1.Total != 3 || line1.Percent != 66 || line1.DueCount != 3 || line1.Overdue != 1 {
		t.Fatalf("line 1 %+v", line1)
	}
	line2 := SummarizeLine(items, "支付", today)
	if line2.Done != 1 || line2.Total != 3 || line2.Percent != 33 || line2.DueCount != 1 || line2.Overdue != 0 {
		t.Fatalf("line 2 %+v", line2)
	}
	if line2.Start != "2026-11-26" || line2.End != "2026-12-10" {
		t.Fatalf("line 2 range %+v", line2)
	}
	line3 := SummarizeLine(items, "验收", today)
	if line3.Done != 0 || line3.Total != 1 || line3.Percent != 0 || line3.DueCount != 1 || line3.Overdue != 1 {
		t.Fatalf("line 3 %+v", line3)
	}
	unscheduled := 0
	for _, item := range items {
		if UnscheduledTask(item) {
			unscheduled++
		}
	}
	if unscheduled != 1 {
		t.Fatal(unscheduled)
	}
	spec := make([]ProgressInput, 0, 14)
	for i := 0; i < 9; i++ {
		spec = append(spec, ProgressInput{Line: "后端", Status: TaskStatusPassed, Due: day("2026-12-01")})
	}
	for i := 0; i < 5; i++ {
		spec = append(spec, ProgressInput{Line: "后端", Status: TaskStatusNotStarted, Due: day("2026-12-20")})
	}
	got := Summarize(spec, today)
	if got.Done != 9 || got.Total != 14 || got.Percent != 64 {
		t.Fatalf("9/14 %+v", got)
	}
	done, linked, ready := LinkedProgress([]TaskStatus{TaskStatusPassed, TaskStatusPendingReview, TaskStatusCancelled})
	if done != 2 || linked != 2 || !ready || MilestoneUnfinished([]TaskStatus{TaskStatusPassed, TaskStatusCancelled}) {
		t.Fatalf("linked %d %d %v", done, linked, ready)
	}
	if !MilestoneUnfinished([]TaskStatus{TaskStatusInProgress, TaskStatusCancelled}) {
		t.Fatal("open linked task")
	}
	if _, _, ready = LinkedProgress(nil); ready {
		t.Fatal("no linked tasks is not ready")
	}
}

func TestMilestoneDateAndReach(t *testing.T) {
	if _, v := CheckMilestoneName("  "); v == nil {
		t.Fatal("blank name")
	}
	if name, v := CheckMilestoneName(" 冻结 "); v != nil || name != "冻结" {
		t.Fatalf("name %q %v", name, v)
	}
	if CheckMilestoneDateChange(true, "  ") == nil || CheckMilestoneDateChange(false, "") != nil {
		t.Fatal("date reason")
	}
	today := *day("2026-12-07")
	if CheckReached(*day("2026-12-08"), today, false, "") == nil {
		t.Fatal("future reached date")
	}
	if CheckReached(today, today, true, "") == nil {
		t.Fatal("unfinished without a note")
	}
	if CheckReached(today, today, true, "还差对账") != nil || CheckReached(*day("2026-12-06"), today, false, "") != nil {
		t.Fatal("allowed reach")
	}
	if CheckUnreach(" ") == nil || CheckUnreach("日期记错了") != nil {
		t.Fatal("unreach")
	}
}

func TestPlaceIDs(t *testing.T) {
	got, v := PlaceIDs([]string{"a", "b", "c"}, "b", true, "")
	if v != nil || strings.Join(got, "") != "bac" {
		t.Fatalf("first %v %v", got, v)
	}
	got, v = PlaceIDs([]string{"a", "b", "c"}, "a", false, "c")
	if v != nil || strings.Join(got, "") != "bca" {
		t.Fatalf("after %v %v", got, v)
	}
	got, v = PlaceIDs([]string{"a", "b"}, "c", false, "")
	if v != nil || strings.Join(got, "") != "abc" {
		t.Fatalf("append %v %v", got, v)
	}
	got, v = PlaceIDs([]string{"a", "b"}, "b", false, "")
	if v != nil || strings.Join(got, "") != "ab" {
		t.Fatalf("stay %v %v", got, v)
	}
	if _, v = PlaceIDs([]string{"a"}, "a", false, "a"); v == nil {
		t.Fatal("follow itself")
	}
	if _, v = PlaceIDs([]string{"a"}, "b", false, "missing"); v == nil {
		t.Fatal("missing anchor")
	}
	if _, v = PlaceIDs([]string{"a"}, "b", true, "a"); v == nil {
		t.Fatal("both")
	}
}

func TestAssignSheet(t *testing.T) {
	lines := []SheetLine{{Name: "收银", Position: 1, Count: 2}, {Name: "支付", Position: 2, Count: 0}}
	rows := []SheetRow{
		{Label: "2.1", Line: "终端", Start: day("2026-12-01"), Due: day("2026-12-04")},
		{Label: "2.1", Line: "终端", Due: day("2026-12-05")},
		{Label: "9.9", Line: " 收银 ", Due: day("2026-12-06")},
		{Line: "支付", Start: day("2026-12-08")},
		{Label: "1.1", Preds: []PredToken{{Ref: "2.1", Kind: "fs"}, {Ref: "nope", Kind: "ss"}}},
	}
	places, created := AssignSheet(lines, nil, nil, rows)
	if len(created) != 1 || created[0] != "终端" {
		t.Fatalf("new lines %v", created)
	}
	if places[0].WBS != "3.1" || places[0].Note != "表里是 2.1，导入后是 3.1" || places[0].Reason != "" {
		t.Fatalf("first %+v", places[0])
	}
	if places[1].Reason != "duplicate_wbs" || places[1].WBS != "3.2" {
		t.Fatalf("duplicate %+v", places[1])
	}
	if places[2].WBS != "1.3" || places[2].Line != "收银" || places[2].Note != "表里是 9.9，导入后是 1.3" {
		t.Fatalf("existing line %+v", places[2])
	}
	if places[3].Reason != "bad_start" {
		t.Fatalf("start without due %+v", places[3])
	}
	if places[4].Reason != "unknown_predecessor" || places[4].Note != "表里是 1.1，导入后没有 WBS 编号" {
		t.Fatalf("unknown %+v", places[4])
	}

	cycleRows := []SheetRow{
		{Label: "2.1", Line: "收银", Due: day("2026-12-04"), Preds: []PredToken{{Ref: "2.3", Kind: "fs"}}},
		{Label: "2.2", Line: "收银", Due: day("2026-12-05"), Preds: []PredToken{{Ref: "v1.0/T3", Kind: "ss"}}},
		{Label: "2.3", Line: "收银", Due: day("2026-12-06"), Preds: []PredToken{{Ref: "2.1", Kind: "fs"}}},
	}
	existing := []SheetTask{{ID: "old", WBS: "1.1", Refs: []string{"v1.0/T3"}}}
	placed, _ := AssignSheet(nil, existing, nil, cycleRows)
	if placed[0].Reason != "1.1 → 1.3 → 1.1" || placed[2].Reason != "1.1 → 1.3 → 1.1" {
		t.Fatalf("cycle %+v %+v", placed[0], placed[2])
	}
	if placed[1].Reason != "" || len(placed[1].Preds) != 1 || placed[1].Preds[0].ID != "old" || placed[1].Preds[0].Kind != "ss" {
		t.Fatalf("existing ref %+v", placed[1])
	}
	if placed[0].WBS != "1.1" || placed[1].WBS != "1.2" || placed[2].WBS != "1.3" {
		t.Fatalf("wbs %+v", placed)
	}
}

package app

import (
	"strings"
	"testing"
)

func TestRequirementCreationOrder(t *testing.T) {
	items := []Requirement{
		{Code: "REQ-2", CreatedAt: "2026-01-02T10:01:00Z"},
		{Code: "REQ-11", CreatedAt: "2026-01-02T10:00:00Z"},
		{Code: "REQ-10", CreatedAt: "2026-01-02T10:01:00Z"},
	}
	for _, tc := range []struct{ key, order, want string }{
		{"created", "", "REQ-10 REQ-2 REQ-11"},
		{"created", "desc", "REQ-10 REQ-2 REQ-11"},
		{"created", "asc", "REQ-11 REQ-2 REQ-10"},
		{"", "", "REQ-2 REQ-11 REQ-10"},
	} {
		got, err := orderRequirements(items, tc.key, tc.order)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, item := range got {
			codes = append(codes, item.Code)
		}
		if strings.Join(codes, " ") != tc.want {
			t.Errorf("%s %s: %v, want %s", tc.key, tc.order, codes, tc.want)
		}
	}
}

func TestOrderTasksAndRequirementsByNumber(t *testing.T) {
	tasks := []Task{
		{Ref: "REQ-001/T10", Code: "T10", Requirement: "REQ-001", Status: "cancelled"},
		{Ref: "v1.0/T3", Code: "T3", Status: "passed"},
		{Ref: "REQ-001/T2", Code: "T2", Requirement: "REQ-001", Status: "not_started"},
		{Ref: "v1.1/T1", Code: "T1", Status: "in_progress"},
		{Ref: "REQ-10/T2", Code: "T2", Requirement: "REQ-10", Status: "pending_review"},
		{Ref: "REQ-2/T10", Code: "T10", Requirement: "REQ-2", Status: "passed"},
		{Ref: "REQ-1000/T1", Code: "T1", Requirement: "REQ-1000", Status: "not_started"},
		{Ref: "REQ-999/T1", Code: "T1", Requirement: "REQ-999", Status: "cancelled"},
	}
	taskCases := []struct {
		name  string
		sort  string
		order string
		want  string
	}{
		{
			name: "task number then requirement number",
			sort: "ref", order: "asc",
			want: "REQ-001/T2 REQ-001/T10 REQ-2/T10 REQ-10/T2 REQ-999/T1 REQ-1000/T1 v1.0/T3 v1.1/T1",
		},
		{
			name: "descending reverses the whole code order",
			sort: "ref", order: "desc",
			want: "v1.1/T1 v1.0/T3 REQ-1000/T1 REQ-999/T1 REQ-10/T2 REQ-2/T10 REQ-001/T10 REQ-001/T2",
		},
		{
			name: "status follows the workflow",
			sort: "status", order: "asc",
			want: "REQ-001/T2 REQ-1000/T1 v1.1/T1 REQ-10/T2 REQ-2/T10 v1.0/T3 REQ-001/T10 REQ-999/T1",
		},
		{
			name: "descending status reverses the workflow",
			sort: "status", order: "desc",
			want: "REQ-001/T10 REQ-999/T1 REQ-2/T10 v1.0/T3 REQ-10/T2 v1.1/T1 REQ-001/T2 REQ-1000/T1",
		},
	}
	for _, tc := range taskCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := orderTasks(append([]Task{}, tasks...), tc.sort, tc.order)
			if err != nil {
				t.Fatal(err)
			}
			if refs := joinRefs(got); refs != tc.want {
				t.Fatalf("%s\n got %s", tc.sort+" "+tc.order, refs)
			}
		})
	}

	// Same status or priority keeps numeric ref order. Descending does not flip it.
	tied := []Task{
		{Ref: "REQ-001/T10", Code: "T10", Requirement: "REQ-001", Status: "not_started", Priority: 2},
		{Ref: "REQ-001/T2", Code: "T2", Requirement: "REQ-001", Status: "not_started", Priority: 2},
	}
	for _, sortKey := range []string{"status", "priority"} {
		for _, order := range []string{"asc", "desc"} {
			got, err := orderTasks(append([]Task{}, tied...), sortKey, order)
			if err != nil {
				t.Fatal(err)
			}
			if refs := joinRefs(got); refs != "REQ-001/T2 REQ-001/T10" {
				t.Fatalf("tie %s %s: %s", sortKey, order, refs)
			}
		}
	}

	same := []Requirement{
		{Code: "REQ-10", Name: "同名", Priority: "high"},
		{Code: "REQ-2", Name: "同名", Priority: "high"},
	}
	for _, sortKey := range []string{"name", "priority"} {
		for _, order := range []string{"asc", "desc"} {
			got, err := orderRequirements(append([]Requirement{}, same...), sortKey, order)
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, item := range got {
				codes = append(codes, item.Code)
			}
			if strings.Join(codes, " ") != "REQ-2 REQ-10" {
				t.Fatalf("requirement tie %s %s: %s", sortKey, order, strings.Join(codes, " "))
			}
		}
	}

	reqs := []Requirement{
		{Code: "REQ-10", Name: "十"},
		{Code: "REQ-2", Name: "二"},
		{Code: "REQ-1000", Name: "千"},
		{Code: "REQ-999", Name: "九"},
		{Code: "REQ-001", Name: "一"},
	}
	reqCases := []struct {
		order string
		want  string
	}{
		{"asc", "REQ-001 REQ-2 REQ-10 REQ-999 REQ-1000"},
		{"desc", "REQ-1000 REQ-999 REQ-10 REQ-2 REQ-001"},
	}
	for _, tc := range reqCases {
		got, err := orderRequirements(append([]Requirement{}, reqs...), "code", tc.order)
		if err != nil {
			t.Fatal(err)
		}
		var codes []string
		for _, item := range got {
			codes = append(codes, item.Code)
		}
		if strings.Join(codes, " ") != tc.want {
			t.Fatalf("requirements %s: %s", tc.order, strings.Join(codes, " "))
		}
	}
}

func joinRefs(items []Task) string {
	refs := make([]string, len(items))
	for i, item := range items {
		refs[i] = item.Ref
	}
	return strings.Join(refs, " ")
}

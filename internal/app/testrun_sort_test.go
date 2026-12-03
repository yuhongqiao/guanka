package app

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/store/storedb"
)

func TestSortRuns(t *testing.T) {
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mid := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	late := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	low := storedb.TestRun{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Number: 1, Name: "Beta", UpdatedAt: mid}
	same := storedb.TestRun{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), Number: 2, Name: "alpha", UpdatedAt: early}
	high := storedb.TestRun{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), Number: 3, Name: "Alpha", UpdatedAt: late}
	stored := []storedb.TestRun{low, same, high}

	kept := append([]storedb.TestRun(nil), stored...)
	sortRuns(kept, "", "asc")
	if runNumbers(kept) != "1,2,3" {
		t.Fatalf("empty sort changed order: %s", runNumbers(kept))
	}

	byNumber := append([]storedb.TestRun(nil), stored...)
	sortRuns(byNumber, "number", "desc")
	if runNumbers(byNumber) != "3,2,1" {
		t.Fatalf("number desc: %s", runNumbers(byNumber))
	}

	byName := append([]storedb.TestRun(nil), stored...)
	sortRuns(byName, "name", "asc")
	if runNumbers(byName) != "2,3,1" {
		t.Fatalf("name asc: %s", runNumbers(byName))
	}

	byUpdated := append([]storedb.TestRun(nil), stored...)
	sortRuns(byUpdated, "updated", "desc")
	if runNumbers(byUpdated) != "3,1,2" {
		t.Fatalf("updated desc: %s", runNumbers(byUpdated))
	}
}

func TestCleanRunQuerySort(t *testing.T) {
	if _, err := cleanRunQuery(RunFilter{Sort: "later"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("sort later: %v", err)
	}
	if _, err := cleanRunQuery(RunFilter{Order: "sideways"}); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("order: %v", err)
	}
	query, err := cleanRunQuery(RunFilter{Sort: "name"})
	if err != nil || query.sort != "name" || query.order != "desc" {
		t.Fatalf("default order: %+v %v", query, err)
	}
	plain, err := cleanRunQuery(RunFilter{})
	if err != nil || plain.sort != "" || plain.order != "" {
		t.Fatalf("unset sort: %+v %v", plain, err)
	}
}

func runNumbers(items []storedb.TestRun) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = strconv.Itoa(int(item.Number))
	}
	return strings.Join(out, ",")
}

package app

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"guanka/internal/store/storedb"
)

func TestFilterAndSortDeployments(t *testing.T) {
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	late := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	prod := storedb.ListDeploymentsRow{
		ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), EnvironmentName: "prod",
		VersionCode: "v2", CommitRef: "bbbb", Note: "上线", DeployedAt: late,
	}
	test := storedb.ListDeploymentsRow{
		ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), EnvironmentName: "test",
		VersionCode: "v1", CommitRef: "aaaa", Note: "联调", DeployedAt: early,
	}
	rows := []storedb.ListDeploymentsRow{prod, test}

	if got := filterDeployments(rows, "联调"); len(got) != 1 || got[0].CommitRef != "aaaa" {
		t.Fatalf("note search: %+v", got)
	}
	if got := filterDeployments(rows, "V2"); len(got) != 1 || got[0].EnvironmentName != "prod" {
		t.Fatalf("version search: %+v", got)
	}

	kept := append([]storedb.ListDeploymentsRow(nil), rows...)
	sortDeployments(kept, "", "asc")
	if kept[0].CommitRef != "bbbb" || kept[1].CommitRef != "aaaa" {
		t.Fatalf("empty sort changed order")
	}

	byName := append([]storedb.ListDeploymentsRow(nil), rows...)
	sortDeployments(byName, "environment", "asc")
	if byName[0].EnvironmentName != "prod" || byName[1].EnvironmentName != "test" {
		t.Fatalf("environment asc: %s %s", byName[0].EnvironmentName, byName[1].EnvironmentName)
	}

	byTime := append([]storedb.ListDeploymentsRow(nil), rows...)
	sortDeployments(byTime, "time", "asc")
	if byTime[0].CommitRef != "aaaa" || byTime[1].CommitRef != "bbbb" {
		t.Fatalf("time asc")
	}
}

func TestCleanDeploymentSort(t *testing.T) {
	if _, _, err := cleanDeploymentSort("later", ""); !errors.As(err, new(*ValidationError)) {
		t.Fatalf("sort: %v", err)
	}
	sortKey, order, err := cleanDeploymentSort("", "asc")
	if err != nil || sortKey != "time" || order != "asc" {
		t.Fatalf("order only: %s %s %v", sortKey, order, err)
	}
	sortKey, order, err = cleanDeploymentSort("", "")
	if err != nil || sortKey != "" || order != "" {
		t.Fatalf("unset: %s %s %v", sortKey, order, err)
	}
}

package app

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

var actionLiteral = regexp.MustCompile(`(?:Action:\s*|action\s*:?=\s*)"([a-z]+(?:_[a-z]+)*\.[a-z]+(?:_[a-z]+)*)"`)
var verbKey = regexp.MustCompile(`^\s+([a-z0-9_]+):`)

func TestActivityActionsMatchTheRecorderAndThePhrases(t *testing.T) {
	seen := scanActions(t)
	listed := append([]string(nil), ActivityActions...)
	slices.Sort(listed)
	if len(slices.Compact(append([]string(nil), listed...))) != len(listed) {
		t.Fatal("ActivityActions has a duplicate")
	}
	if !slices.Equal(seen, listed) {
		t.Fatalf("recorded actions\n%s\nlist\n%s", strings.Join(seen, "\n"), strings.Join(listed, "\n"))
	}
	blocks := verbBlocks(t)
	if len(blocks) != 2 {
		t.Fatalf("verb blocks = %d", len(blocks))
	}
	for _, action := range listed {
		key := strings.ReplaceAll(action, ".", "_")
		for _, block := range blocks {
			if !block[key] {
				t.Errorf("activity.verbs.%s is missing", key)
			}
		}
	}
}

func scanActions(t *testing.T) []string {
	t.Helper()
	dir := sourceDir(t)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range actionLiteral.FindAllStringSubmatch(string(raw), -1) {
			found[match[1]] = true
		}
	}
	out := make([]string, 0, len(found))
	for action := range found {
		out = append(out, action)
	}
	slices.Sort(out)
	return out
}

func verbBlocks(t *testing.T) []map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sourceDir(t), "..", "..", "web", "src", "i18n", "common.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var blocks []map[string]bool
	var current map[string]bool
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "verbs: {") {
			current = map[string]bool{}
			continue
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(line, "      }") {
			blocks = append(blocks, current)
			current = nil
			continue
		}
		if match := verbKey.FindStringSubmatch(line); match != nil {
			current[match[1]] = true
		}
	}
	return blocks
}

func sourceDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	return filepath.Dir(file)
}

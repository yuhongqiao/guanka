package domain

import (
	"slices"
	"testing"
)

func TestMentions(t *testing.T) {
	for _, tc := range []struct {
		body string
		want []string
	}{
		{"@林夏，@dev.lin. @qa-1", []string{"林夏", "dev.lin", "qa-1"}},
		{"a@example.com @@dev", nil},
		{"@小林同学", []string{"小林同学"}},
	} {
		if got := Mentions(tc.body); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v", tc.body, got)
		}
	}
}

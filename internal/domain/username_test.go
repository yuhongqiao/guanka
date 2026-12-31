package domain

import (
	"strings"
	"testing"
)

func TestValidUsername(t *testing.T) {
	for name, want := range map[string]bool{
		"": false, "a": false, "01": true, "li.mei_1-2": true, "li mei": false, "li@x.test": false,
		"_lin": false, "li/mei": false, strings.Repeat("x", 32): true, strings.Repeat("x", 33): false,
	} {
		if ValidUsername(name) != want {
			t.Errorf("username %q: want %v", name, want)
		}
	}
}

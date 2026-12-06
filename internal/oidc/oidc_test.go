package oidc

import (
	"context"
	"errors"
	"testing"
)

func TestFinishRejectsStateBeforeNetwork(t *testing.T) {
	_, err := Finish(context.Background(), Config{Issuer: "http://127.0.0.1:1"}, Pending{State: "expected", Nonce: "n", Verifier: "v"}, "code", "other")
	if !errors.Is(err, ErrState) {
		t.Fatalf("state = %v", err)
	}
}

package app

import (
	"strings"
	"testing"
)

func TestPasswordUsesArgon2id(t *testing.T) {
	const password = "correct-horse-1"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	// OWASP minimum: argon2id, 19 MiB, 2 iterations, 1 thread.
	const prefix = "$argon2id$v=19$m=19456,t=2,p=1$"
	if !strings.HasPrefix(hash, prefix) {
		t.Fatalf("hash = %s", hash)
	}
	if !CheckPassword(hash, password) {
		t.Fatal("the same password did not match")
	}
	if CheckPassword(hash, "other-password-1") {
		t.Fatal("a different password matched")
	}
}

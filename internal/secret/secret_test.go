package secret_test

import (
	"errors"
	"strings"
	"testing"

	"guanka/internal/secret"
)

func TestRoundTripAndWrongKey(t *testing.T) {
	box, err := secret.New(strings.Repeat("a", 32))
	if err != nil {
		t.Fatal(err)
	}
	token, err := box.Encrypt("smtp-password")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(token, "smtp-password") {
		t.Fatal("ciphertext contains the password")
	}
	got, err := box.Decrypt(token)
	if err != nil || got != "smtp-password" {
		t.Fatalf("decrypt = %q %v", got, err)
	}
	other, err := secret.New(strings.Repeat("b", 32))
	if err != nil {
		t.Fatal(err)
	}
	_, err = other.Decrypt(token)
	if !errors.Is(err, secret.ErrCannotDecrypt) {
		t.Fatalf("wrong key: %v", err)
	}
	_, err = box.Decrypt("not-a-token")
	if !errors.Is(err, secret.ErrCannotDecrypt) {
		t.Fatalf("plain text: %v", err)
	}

	sealed, err := box.Seal([]byte("shop-test-password"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sealed), "shop-test-password") {
		t.Fatal("sealed bytes contain the password")
	}
	opened, err := box.Open(sealed)
	if err != nil || string(opened) != "shop-test-password" {
		t.Fatalf("open = %q %v", opened, err)
	}
	if _, err = other.Open(sealed); !errors.Is(err, secret.ErrCannotDecrypt) {
		t.Fatalf("wrong key bytes: %v", err)
	}
}

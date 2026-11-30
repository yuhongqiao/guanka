// Package secret encrypts short configuration values with AES-256-GCM.
// The key is the SHA-256 of APP_SECRET. A different secret cannot decrypt old
// values; Decrypt returns ErrCannotDecrypt instead of the ciphertext.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

// ErrCannotDecrypt means the value was not produced by this APP_SECRET.
var ErrCannotDecrypt = errors.New("APP_SECRET cannot decrypt this value")

const prefix = "enc:v1:"

// Box encrypts and decrypts with one key.
type Box struct {
	aead cipher.AEAD
}

// New derives a key from appSecret. appSecret must already be at least 32 characters.
func New(appSecret string) (*Box, error) {
	sum := sha256.Sum256([]byte(appSecret))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt returns a prefixed token. The same plaintext encrypts differently each time.
func (b *Box) Encrypt(plain string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return prefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Seal encrypts raw bytes. The result is nonce plus ciphertext, with no prefix.
// Credentials use this so the database stores bytes, not a string token.
func (b *Box) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open reverses Seal. A short value or another key returns ErrCannotDecrypt.
func (b *Box) Open(sealed []byte) ([]byte, error) {
	if b == nil || len(sealed) < b.aead.NonceSize() {
		return nil, ErrCannotDecrypt
	}
	nonce, body := sealed[:b.aead.NonceSize()], sealed[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return nil, fmt.Errorf("%w", ErrCannotDecrypt)
	}
	return plain, nil
}

// Decrypt reverses Encrypt. A value without the prefix is rejected, as is a
// value sealed with another key.
func (b *Box) Decrypt(token string) (string, error) {
	if len(token) < len(prefix) || token[:len(prefix)] != prefix {
		return "", ErrCannotDecrypt
	}
	raw, err := base64.RawStdEncoding.DecodeString(token[len(prefix):])
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrCannotDecrypt
	}
	nonce, body := raw[:b.aead.NonceSize()], raw[b.aead.NonceSize():]
	plain, err := b.aead.Open(nil, nonce, body, nil)
	if err != nil {
		return "", fmt.Errorf("%w", ErrCannotDecrypt)
	}
	return string(plain), nil
}

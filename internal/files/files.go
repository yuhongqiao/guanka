// Package files stores uploads by their SHA-256 so the same bytes are kept once.
package files

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// ErrTooLarge is returned when the reader exceeds the configured maximum.
// The upload route answers it with 413.
var ErrTooLarge = errors.New("upload is larger than MAX_UPLOAD_MB")

// HTTPStatus maps a store error to the status the upload route returns.
func HTTPStatus(err error) int {
	if errors.Is(err, ErrTooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	if errors.Is(err, os.ErrNotExist) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

// Store is a directory of content-addressed files.
type Store struct {
	Dir      string
	MaxBytes int64
}

// Save copies r into the store and returns the hex SHA-256 and the size.
// A second save of the same bytes does not write another copy.
func (s Store) Save(r io.Reader) (string, int64, error) {
	if s.MaxBytes < 1 {
		return "", 0, errors.New("upload limit is not configured")
	}
	tmp, err := os.CreateTemp(s.Dir, "upload-*")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if mk := os.MkdirAll(s.Dir, 0o750); mk != nil {
				return "", 0, mk
			}
			tmp, err = os.CreateTemp(s.Dir, "upload-*")
		}
		if err != nil {
			return "", 0, err
		}
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	defer tmp.Close()

	hash := sha256.New()
	n, err := io.Copy(tmp, io.TeeReader(io.LimitReader(r, s.MaxBytes+1), hash))
	if err != nil {
		return "", 0, err
	}
	if n > s.MaxBytes {
		return "", 0, ErrTooLarge
	}
	if err := tmp.Close(); err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	dest := s.path(sum)
	if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
		return "", 0, err
	}
	if _, err := os.Stat(dest); err == nil {
		return sum, n, nil
	}
	if err := os.Rename(tmp.Name(), dest); err != nil {
		return "", 0, err
	}
	return sum, n, nil
}

// Open opens a stored object. The caller closes it.
func (s Store) Open(sum string) (*os.File, error) {
	if len(sum) != 64 {
		return nil, os.ErrNotExist
	}
	return os.Open(s.path(sum))
}

// Exists reports whether this hash is already stored as a regular file.
func (s Store) Exists(sum string) bool {
	if len(sum) != 64 {
		return false
	}
	info, err := os.Lstat(s.path(sum))
	return err == nil && info.Mode().IsRegular()
}

// Remove deletes one stored object. A missing object is not an error.
// An empty prefix directory is removed too, so a rejected upload leaves nothing behind.
func (s Store) Remove(sum string) error {
	if len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
		return nil
	}
	dest := s.path(sum)
	err := os.Remove(dest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = os.Remove(filepath.Dir(dest))
	return nil
}

func (s Store) path(sum string) string {
	return filepath.Join(s.Dir, sum[:2], sum)
}

// DownloadHeaders sets the headers from 模块设计 §9.
// Images are returned as images. Everything else is a download.
// Both kinds are sandboxed and marked nosniff.
func DownloadHeaders(h http.Header, filename, media string) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox")
	if strings.HasPrefix(strings.ToLower(media), "image/") {
		h.Set("Content-Type", media)
		h.Del("Content-Disposition")
		return
	}
	if media == "" {
		media = "application/octet-stream"
	}
	h.Set("Content-Type", media)
	h.Set("Content-Disposition", "attachment; filename="+strconvQuote(filename))
}

func strconvQuote(name string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "").Replace(name) + `"`
}

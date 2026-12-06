// Package app is the service layer: one transaction per exported method,
// membership and domain rules inside it, and an activity row for every write.
package app

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrNotFound is returned when a row is missing. HTTP maps it to 404.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a row changed under us, or when Postgres
// reports a deadlock or a serialization failure. HTTP maps it to 409 CONFLICT.
var ErrConflict = errors.New("conflict")

// ErrUnauthenticated is a missing or expired session, or an MCP token that is
// no longer valid. HTTP maps it to 401 UNAUTHENTICATED.
var ErrUnauthenticated = errors.New("unauthenticated")

// ErrInvalidCredentials is a failed login. Disabled accounts use it too, so
// the message does not say which part was wrong.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrAccountLocked is a login refused because the account failed too many times.
var ErrAccountLocked = errors.New("account locked")

// ErrRateLimited is too many login attempts or MCP calls. HTTP maps it to 429.
var ErrRateLimited = errors.New("rate limited")

// ErrTooLarge is an upload over MAX_UPLOAD_MB, or a repository over the sync cap.
// HTTP maps it to 413.
var ErrTooLarge = errors.New("payload too large")

// ErrInvalidSignature is a webhook whose signature does not match. HTTP maps it to 401.
var ErrInvalidSignature = errors.New("invalid signature")

// ErrSyncFailed is a fetch that did not complete. The git text is logged, not returned.
// SyncFailedError carries the category. HTTP maps it to 409.
var ErrSyncFailed = errors.New("sync failed")

// SyncFailedError is a fetch that did not complete. Reason is auth, not_found,
// network, or other. Unwrap returns ErrSyncFailed.
type SyncFailedError struct {
	Reason string
}

func (e *SyncFailedError) Error() string {
	if e == nil || e.Reason == "" {
		return ErrSyncFailed.Error()
	}
	return ErrSyncFailed.Error() + ": " + e.Reason
}

func (e *SyncFailedError) Unwrap() error { return ErrSyncFailed }

// SyncFailureReason is the category on a sync failure. Anything else is other,
// so a response never repeats git's own text.
func SyncFailureReason(err error) string {
	var failed *SyncFailedError
	if errors.As(err, &failed) {
		switch failed.Reason {
		case "auth", "not_found", "network", "other":
			return failed.Reason
		}
	}
	return "other"
}

// AlreadyExistsError is a unique-constraint violation. Location is the
// request field the client should see, such as "body.email". An empty
// Location means the constraint was not in the caller's map.
type AlreadyExistsError struct {
	Location   string
	Constraint string
}

func (e *AlreadyExistsError) Error() string {
	if e.Location != "" {
		return "already exists: " + e.Location
	}
	return "already exists: " + e.Constraint
}

// FieldError is one invalid input. Location uses the API path, such as "body.name".
type FieldError struct {
	Location string
	Message  string
}

// ValidationError is one or more invalid inputs. HTTP maps it to 422.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { return "validation failed" }

// MapDBError turns a driver error into an app error. constraints maps a
// unique-constraint name to a field location. Check violations (23514) are
// left untouched: they mean a rule missed a case and should surface as an
// internal error. A nil error returns nil.
func MapDBError(err error, constraints map[string]string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return &AlreadyExistsError{Location: constraints[pg.ConstraintName], Constraint: pg.ConstraintName}
		case "40P01", "40001":
			return fmt.Errorf("%w: %s", ErrConflict, pg.Code)
		}
	}
	return err
}

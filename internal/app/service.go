package app

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/files"
	"guanka/internal/gitsync"
	"guanka/internal/secret"
	"guanka/internal/store"
	"guanka/internal/store/storedb"
)

// Service holds the database pool and the clock. Tests replace the clock.
// Exported methods open their own transaction. Steps that must run inside
// another module's transaction are unexported and take *storedb.Queries.
type Service struct {
	pool          *pgxpool.Pool
	now           func() time.Time
	loginLimit    *windowLimit
	mcpLimit      *windowLimit
	passwordSlots chan struct{}
	box           *secret.Box
	files         files.Store
	syncLimit     *windowLimit
	syncMu        sync.Mutex
	repoFetcher   func(context.Context, gitsync.Request) (gitsync.Result, error)
	publicURL     string
	prototypeURL  string
	appSecret     string
	signupFromEnv atomic.Bool
	inbox         inboxSignals
}

// New returns a service that uses time.Now. pool stays open for the process.
func New(pool *pgxpool.Pool) *Service {
	s := &Service{pool: pool, now: time.Now, passwordSlots: make(chan struct{}, 4)}
	s.loginLimit = newWindow(func() time.Time { return s.now() }, 10, time.Minute)
	s.mcpLimit = newWindow(func() time.Time { return s.now() }, 120, time.Minute)
	s.syncLimit = newWindow(func() time.Time { return s.now() }, 1, time.Minute)
	return s
}

// SetRepoFetcher replaces the git fetch. Tests point it at a local repository.
// Nil uses the real fetch.
func (s *Service) SetRepoFetcher(fetch func(context.Context, gitsync.Request) (gitsync.Result, error)) {
	s.repoFetcher = fetch
}

// SetPublicURL is the address users open. Webhook addresses and the single sign-on callback are built from it.
func (s *Service) SetPublicURL(raw string) {
	s.publicURL = strings.TrimRight(strings.TrimSpace(raw), "/")
}

// SetSignupFromEnv records ALLOW_SIGNUP. True forces self-service registration on.
func (s *Service) SetSignupFromEnv(open bool) { s.signupFromEnv.Store(open) }

// SetPrototype is the separate origin that serves HTML prototypes, plus the
// secret that signs a short-lived preview address. An empty address disables preview.
func (s *Service) SetPrototype(base, appSecret string) {
	s.prototypeURL = strings.TrimRight(strings.TrimSpace(base), "/")
	s.appSecret = appSecret
}

// withPassword runs fn while holding one of the few argon2 slots, so a burst of
// logins cannot pin every CPU. The slot is released when fn returns.
func (s *Service) withPassword(ctx context.Context, fn func()) error {
	select {
	case s.passwordSlots <- struct{}{}:
		defer func() { <-s.passwordSlots }()
		fn()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SetFiles tells the service where uploads go and how large one file may be.
func (s *Service) SetFiles(dir string, maxBytes int64) {
	s.files = files.Store{Dir: dir, MaxBytes: maxBytes}
}

// UploadLimit returns the maximum decoded file size in bytes.
func (s *Service) UploadLimit() int64 { return s.files.MaxBytes }

// SetNow replaces the clock. Tests use it so expiry does not depend on the wall clock.
func (s *Service) SetNow(now func() time.Time) {
	if now == nil {
		s.now = time.Now
		return
	}
	s.now = now
}

// Now returns the service clock, in the server's local zone.
func (s *Service) Now() time.Time { return s.now() }

// Today returns the calendar date of the service clock in the server's zone.
// Callers pass it to date columns instead of CURRENT_DATE.
func (s *Service) Today() time.Time {
	y, m, d := s.now().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, s.now().Location())
}

func (s *Service) tx(ctx context.Context, constraints map[string]string, fn func(q *storedb.Queries) error) error {
	var changes map[uuid.UUID]bool
	err := store.InTx(ctx, s.pool, func(q *storedb.Queries) error {
		defer func() {
			if pending, ok := s.inbox.pending.LoadAndDelete(q); ok {
				changes = pending.(map[uuid.UUID]bool)
			}
		}()
		return fn(q)
	})
	if err == nil && len(changes) > 0 {
		s.inbox.publish(changes)
	}
	return MapDBError(err, constraints)
}

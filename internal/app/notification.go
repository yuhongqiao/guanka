package app

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"

	"guanka/internal/store/storedb"
)

// Notification contains a title and a local destination, never a comment body.
type Notification struct {
	ID        uuid.UUID `json:"id"`
	Event     string    `json:"event"`
	Project   string    `json:"project"`
	Title     string    `json:"title"`
	Link      string    `json:"link"`
	CreatedAt time.Time `json:"createdAt"`
	Read      bool      `json:"read"`
}

// Inbox counts all visible unread items regardless of the requested page.
type Inbox struct {
	Unread int64          `json:"unread"`
	Items  []Notification `json:"items"`
	More   bool           `json:"more"`
}

// Notifications lists only the signed-in person's active memberships.
func (s *Service) Notifications(ctx context.Context, actor Actor, unread bool, limit, offset int) (Inbox, error) {
	if actor.Kind != KindHuman {
		return Inbox{}, ErrUnauthenticated
	}
	lim, off, err := page(limit, offset)
	if err != nil {
		return Inbox{}, err
	}
	var out Inbox
	err = s.tx(ctx, nil, func(q *storedb.Queries) error {
		count, err := q.CountUnreadNotifications(ctx, actor.UserID)
		if err != nil {
			return err
		}
		out.Unread = count
		out.Items = []Notification{}
		if unread && count == 0 {
			return nil
		}
		rows, err := q.ListNotifications(ctx, storedb.ListNotificationsParams{
			UserID: actor.UserID, Unread: unread, RowLimit: lim + 1, RowOffset: off,
		})
		if err != nil {
			return err
		}
		out.More = len(rows) > int(lim)
		for _, row := range rows[:min(len(rows), int(lim))] {
			out.Items = append(out.Items, Notification{
				ID: row.ID, Event: row.Event, Project: row.Name, Title: row.Title,
				Link:      "/projects/" + url.PathEscape(row.Code) + "/" + row.Link,
				CreatedAt: row.CreatedAt, Read: row.ReadAt != nil,
			})
		}
		return nil
	})
	return out, err
}

// ReadNotifications marks one or all visible items read. Unknown IDs are no-ops.
func (s *Service) ReadNotifications(ctx context.Context, actor Actor, id *uuid.UUID) error {
	if actor.Kind != KindHuman {
		return ErrUnauthenticated
	}
	n, err := storedb.New(s.pool).ReadNotifications(ctx, storedb.ReadNotificationsParams{UserID: actor.UserID, ID: id})
	if err == nil && n > 0 {
		s.inbox.publish(map[uuid.UUID]bool{actor.UserID: false})
	}
	return MapDBError(err, nil)
}

type audience struct {
	users    []uuid.UUID
	agent    *uuid.UUID
	managers bool
}

func assigned(user, agent *uuid.UUID) audience {
	a := audience{agent: agent}
	if user != nil {
		a.users = []uuid.UUID{*user}
	}
	return a
}

func (s *Service) deliver(ctx context.Context, q *storedb.Queries, actor Actor, project uuid.UUID, event, title, link string, to audience) error {
	if len(to.users) == 0 && to.agent == nil && !to.managers {
		return nil
	}
	ids, err := q.DeliverNotifications(ctx, storedb.DeliverNotificationsParams{
		ProjectID: project, Event: event, Title: title, Link: link, Sender: actor.UserID,
		Recipients: to.users, AgentID: to.agent, Managers: to.managers,
	})
	if err == nil {
		s.queueInbox(q, ids, true)
	}
	return err
}

func (s *Service) refreshTarget(ctx context.Context, q *storedb.Queries, project uuid.UUID, link string) error {
	ids, err := q.NotificationRecipientsForTarget(ctx, storedb.NotificationRecipientsForTargetParams{ProjectID: &project, Link: link})
	if err == nil {
		s.queueInbox(q, ids, false)
	}
	return err
}

// Handlers need to refresh their queues without receiving another message.
func (s *Service) refreshDesk(q *storedb.Queries, handlers ...*uuid.UUID) {
	for _, id := range handlers {
		if id != nil {
			s.queueInbox(q, []uuid.UUID{*id}, false)
		}
	}
}

func (s *Service) queueInbox(q *storedb.Queries, ids []uuid.UUID, arrived bool) {
	if len(ids) == 0 {
		return
	}
	// Each transaction owns its Queries pointer and writes this set serially.
	// Service.tx discards it on rollback and signals once per recipient.
	pending, _ := s.inbox.pending.LoadOrStore(q, make(map[uuid.UUID]bool))
	changes := pending.(map[uuid.UUID]bool)
	for _, id := range ids {
		changes[id] = changes[id] || arrived
	}
}

type inboxSignals struct {
	pending   sync.Map
	mu        sync.Mutex
	listeners map[uuid.UUID]map[chan bool]struct{}
}

// WatchInbox signals arrivals (true) or read receipts (false), without exposing content.
func (s *Service) WatchInbox(actor Actor) (<-chan bool, func(), error) {
	if actor.Kind != KindHuman {
		return nil, nil, ErrUnauthenticated
	}
	h := &s.inbox
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.listeners == nil {
		h.listeners = make(map[uuid.UUID]map[chan bool]struct{})
	}
	id := actor.UserID
	if h.listeners[id] == nil {
		h.listeners[id] = make(map[chan bool]struct{})
	}
	ch := make(chan bool, 1)
	h.listeners[id][ch] = struct{}{}
	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.listeners[id], ch)
		if len(h.listeners[id]) == 0 {
			delete(h.listeners, id)
		}
	}, nil
}

func (h *inboxSignals) publish(changes map[uuid.UUID]bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, arrived := range changes {
		for ch := range h.listeners[id] {
			// Coalesce a slow tab's refreshes, but never demote an arrival
			// to a read receipt. Only publishers holding mu can fill ch.
			select {
			case pending := <-ch:
				ch <- pending || arrived
			default:
				ch <- arrived
			}
		}
	}
}

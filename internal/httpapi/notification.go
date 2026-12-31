package httpapi

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
)

func registerNotifications(api huma.API, deps Deps) {
	huma.Register(api, huma.Operation{OperationID: "notifications", Method: http.MethodGet, Path: "/api/notifications", Tags: []string{"me"}},
		func(ctx context.Context, in *struct {
			Unread bool `query:"unread"`
			Limit  int  `query:"limit" minimum:"1" maximum:"200" default:"50"`
			Offset int  `query:"offset" minimum:"0" maximum:"2147483647"`
		}) (*body[app.Inbox], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			value, err := svc.Notifications(ctx, who, in.Unread, in.Limit, in.Offset)
			return result(ctx, value, err)
		})
	huma.Register(api, huma.Operation{OperationID: "read-notifications", Method: http.MethodPost, Path: "/api/notifications/read", Tags: []string{"me"}},
		func(ctx context.Context, in *struct {
			Body struct {
				ID string `json:"id" doc:"Notification UUID or all."`
			}
		}) (*body[struct{}], error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			if in.Body.ID == "all" {
				err = svc.ReadNotifications(ctx, who, nil)
			} else {
				id, parseErr := parseID(in.Body.ID, "body.id")
				if parseErr != nil {
					return nil, fail(ctx, parseErr)
				}
				err = svc.ReadNotifications(ctx, who, &id)
			}
			return result(ctx, struct{}{}, err)
		})
	huma.Register(api, huma.Operation{OperationID: "notification-events", Method: http.MethodGet, Path: "/api/notifications/events", Tags: []string{"me"}, Summary: "Server-sent refresh signals for the signed-in user"},
		func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
			who, svc, err := actorService(ctx, deps)
			if err != nil {
				return nil, err
			}
			changes, stop, err := svc.WatchInbox(who)
			if err != nil {
				return nil, fail(ctx, err)
			}
			return &huma.StreamResponse{Body: func(h huma.Context) {
				defer stop()
				streamInbox(ctx, h, changes, deps.Shutdown)
			}}, nil
		})
}

func streamInbox(ctx context.Context, h huma.Context, changes <-chan bool, shutdown <-chan struct{}) {
	h.SetHeader("Content-Type", "text/event-stream")
	h.SetHeader("Cache-Control", "no-store")
	h.SetHeader("X-Accel-Buffering", "no")
	w, ok := h.BodyWriter().(http.ResponseWriter)
	if !ok {
		return
	}
	controller := http.NewResponseController(w)
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	// Reconnect periodically to recheck the session, including quiet tabs.
	expiry := time.NewTimer(10 * time.Minute)
	defer expiry.Stop()
	frame := "data: ready\n\n"
	for {
		if _, err := io.WriteString(w, frame); err != nil || controller.Flush() != nil {
			return
		}
		select {
		case <-shutdown:
			return
		case <-ctx.Done():
			return
		case <-expiry.C:
			return
		case <-tick.C:
			frame = ": keepalive\n\n"
		case arrived := <-changes:
			frame = "data: read\n\n"
			if arrived {
				frame = "data: new\n\n"
			}
		}
	}
}

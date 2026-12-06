package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/domain"
)

// exportGate serves the delivery list as HTML or CSV before huma, because one operation
// has one JSON schema. json and any other format continue to the API.
func exportGate(deps Deps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project, version, ok := deliveryExportPath(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
		if format != "html" && format != "csv" {
			next.ServeHTTP(w, r)
			return
		}
		svc, err := deps.service()
		if err != nil {
			writeError(w, newError(http.StatusInternalServerError, ""))
			return
		}
		token := cookieValue(r.Header.Get("Cookie"), "guanka_session")
		session, err := svc.CurrentUser(r.Context(), token)
		if err != nil {
			writeGateError(w, r, err)
			return
		}
		if session.Renewed {
			maxAge := int(time.Until(session.ExpiresAt).Seconds())
			if maxAge < 0 {
				maxAge = 0
			}
			w.Header().Add("Set-Cookie", deps.SessionCookie(token, maxAge).String())
		}
		if session.User.MustChangePassword {
			writeError(w, &ErrorBody{status: http.StatusForbidden, Err: ErrorInfo{
				Code: string(domain.CodePasswordChangeRequired), Message: "change the password before doing anything else",
			}})
			return
		}
		file, err := svc.ExportDelivery(r.Context(), app.Human(session.User.ID, app.SourceWeb), project, version, format)
		if err != nil {
			writeGateError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", file.ContentType)
		w.Header().Set("Content-Disposition", file.Disposition)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(file.Body)
	})
}

func deliveryExportPath(r *http.Request) (project, version string, ok bool) {
	if r.Method != http.MethodGet {
		return "", "", false
	}
	rest, found := strings.CutPrefix(r.URL.Path, "/api/projects/")
	if !found {
		return "", "", false
	}
	project, rest, found = strings.Cut(rest, "/versions/")
	if !found || project == "" || strings.Contains(project, "/") {
		return "", "", false
	}
	version, suffix, found := strings.Cut(rest, "/")
	if !found || version == "" || suffix != "delivery" {
		return "", "", false
	}
	return project, version, true
}

func writeGateError(w http.ResponseWriter, r *http.Request, err error) {
	rendered := fail(r.Context(), err)
	var status huma.StatusError
	if errors.As(rendered, &status) {
		writeError(w, status)
		return
	}
	writeError(w, newError(http.StatusInternalServerError, ""))
}

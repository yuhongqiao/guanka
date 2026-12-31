package httpapi

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func init() {
	modules = append([]module{registerPlatform}, modules...)
}

func registerPlatform(api huma.API, deps Deps) {
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		path := ctx.URL().Path
		if attachmentPost(ctx.Method(), path, ctx.Header("Content-Type")) {
			if ctx.Header("X-Guanka-Upload") != "1" {
				writeAPIError(ctx, http.StatusForbidden, string(domain.CodeForbidden), "the upload header is required")
				return
			}
		} else if strings.HasPrefix(path, "/api/") && ctx.Method() != http.MethodGet && ctx.Method() != http.MethodHead {
			if !jsonContentType(ctx.Header("Content-Type")) {
				_ = huma.WriteErr(api, ctx, http.StatusUnsupportedMediaType, "unsupported media type")
				return
			}
		}
		if !publicAPI(ctx.Method(), path) {
			svc, err := deps.service()
			if err != nil {
				_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal server error")
				return
			}
			token := cookieValue(ctx.Header("Cookie"), "guanka_session")
			session, err := svc.CurrentUser(ctx.Context(), token)
			if err != nil {
				if errors.Is(err, app.ErrUnauthenticated) {
					_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "sign in")
					return
				}
				_ = fail(ctx.Context(), err)
				_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal server error")
				return
			}
			if session.Renewed {
				maxAge := int(time.Until(session.ExpiresAt).Seconds())
				if maxAge < 0 {
					maxAge = 0
				}
				ctx.AppendHeader("Set-Cookie", deps.SessionCookie(token, maxAge).String())
			}
			if session.User.MustChangePassword && !domain.AllowsDuringPasswordChange(ctx.Method(), path) {
				writeAPIError(ctx, http.StatusForbidden, string(domain.CodePasswordChangeRequired), "change the password before doing anything else")
				return
			}
			ctx = huma.WithValue(ctx, currentUserKey{}, session.User)
		}
		next(ctx)
	})
	registerAuth(api, deps)
	registerOIDC(api, deps)
	registerAdmin(api, deps)
	registerOrg(api, deps)
	registerProject(api, deps)
	registerOnboarding(api, deps)
	registerDesk(api, deps)
	registerNotifications(api, deps)
	registerWork(api, deps)
}

func writeAPIError(ctx huma.Context, status int, code, message string) {
	ctx.SetStatus(status)
	ctx.SetHeader("Content-Type", "application/json")
	_ = json.NewEncoder(ctx.BodyWriter()).Encode(struct {
		Err ErrorInfo `json:"error"`
	}{Err: ErrorInfo{Code: code, Message: message}})
}

func attachmentPost(method, path, contentType string) bool {
	if method != http.MethodPost {
		return false
	}
	rest, ok := strings.CutPrefix(path, "/api/projects/")
	if !ok {
		return false
	}
	project, suffix, ok := strings.Cut(rest, "/")
	if !ok || project == "" || strings.Contains(project, "/") {
		return false
	}
	if suffix != "attachments" && !masterDocUpload(suffix) {
		return false
	}
	media, _, err := mime.ParseMediaType(contentType)
	return err == nil && media == "multipart/form-data"
}

func masterDocUpload(suffix string) bool {
	kind, tail, ok := strings.Cut(suffix, "/")
	if !ok || kind != "master-docs" {
		return false
	}
	docKind, file, ok := strings.Cut(tail, "/")
	return ok && docKind != "" && !strings.Contains(docKind, "/") && file == "file"
}

func jsonContentType(header string) bool {
	media, _, err := mime.ParseMediaType(strings.TrimSpace(header))
	return err == nil && media == "application/json"
}

func publicAPI(method, path string) bool {
	switch {
	case path == "/api/health":
		return true
	case method == http.MethodPost && path == "/api/auth/login":
		return true
	case method == http.MethodPost && path == "/api/auth/register":
		return true
	case method == http.MethodGet && path == "/api/auth/options":
		return true
	case method == http.MethodGet && (path == "/api/auth/oidc/start" || path == "/api/auth/oidc/callback"):
		return true
	case strings.HasPrefix(path, "/api/meta/"):
		return true
	case strings.HasPrefix(path, "/api/openapi"), path == "/api/docs", strings.HasPrefix(path, "/api/schemas"):
		return true
	default:
		return false
	}
}

func cookieValue(header, name string) string {
	header = strings.TrimSpace(header)
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		key, value, ok := strings.Cut(part, "=")
		if ok && key == name {
			return value
		}
	}
	return ""
}

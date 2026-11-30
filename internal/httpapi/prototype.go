package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"guanka/internal/app"
)

// PrototypeHandler serves HTML prototypes on their own origin. It does not read
// the session cookie and does not set one. The token in the path is the only check.
func PrototypeHandler(svc *app.Service, publicURL, appSecret string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /p/{token}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", prototypeCSP(publicURL))
		if svc == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		project, ok := openPreviewToken(appSecret, r.PathValue("token"), svc.Now())
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		data, err := svc.OpenPrototype(r.Context(), project, r.PathValue("path"))
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.Set("Content-Type", prototypeMedia(r.PathValue("path")))
		_, _ = w.Write(data)
	})
	return mux
}

func prototypeCSP(publicURL string) string {
	origin := "'none'"
	if parsed, err := url.Parse(publicURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		candidate := parsed.Scheme + "://" + parsed.Host
		if !strings.ContainsAny(candidate, " ;'\"") {
			origin = candidate
		}
	}
	return "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval'; style-src 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors " + origin
}

func openPreviewToken(secret, token string, now time.Time) (string, bool) {
	encoded, sigEncoded, ok := strings.Cut(token, ".")
	if !ok || secret == "" {
		return "", false
	}
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", false
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigEncoded)
	if err != nil {
		return "", false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return "", false
	}
	project, expRaw, ok := strings.Cut(string(payload), "|")
	if !ok || project == "" {
		return "", false
	}
	exp, err := strconv.ParseInt(expRaw, 10, 64)
	if err != nil || now.Unix() > exp {
		return "", false
	}
	return project, true
}

func prototypeMedia(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

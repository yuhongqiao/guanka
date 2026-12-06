package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html"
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
// prototypeURL is PROTOTYPE_URL. Its origin is added to the script, style, image,
// and font sources so a prototype can load its own files.
func PrototypeHandler(svc *app.Service, publicURL, prototypeURL, appSecret string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /p/{token}/{path...}", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", prototypeCSP(publicURL, prototypeURL))
		if svc == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		project, ok := openPreviewToken(appSecret, r.PathValue("token"), svc.Now())
		if !ok {
			zh, en := previewProductName(r.Context(), svc)
			writePreviewNote(w, http.StatusUnauthorized, "预览已过期", "预览已过期。回到"+zh+"重新打开原型。", "This preview has expired. Go back to "+en+" and open the prototype again.")
			return
		}
		data, err := svc.OpenPrototype(r.Context(), project, r.PathValue("path"))
		if err != nil {
			writePreviewNote(w, http.StatusNotFound, "没有这个文件", "原型里没有这个文件。", "This file is not in the prototype.")
			return
		}
		h.Set("Content-Type", prototypeMedia(r.PathValue("path")))
		// The sandboxed preview page has a null origin. Module scripts and fonts
		// are cross-origin from there, so the file response needs this header.
		// The note pages (401, 404) do not. This server does not use cookies.
		h.Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(data)
	})
	return mux
}

func writePreviewNote(w http.ResponseWriter, status int, title, zh, en string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!DOCTYPE html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\"><title>%s</title></head><body style=\"font-family:sans-serif;margin:2rem\"><p>%s</p><p>%s</p></body></html>", html.EscapeString(title), html.EscapeString(zh), html.EscapeString(en))
}

// previewProductName uses the saved system name on both sentences. An empty
// name, or a lookup that fails, keeps 关卡 and Guanka.
func previewProductName(ctx context.Context, svc *app.Service) (string, string) {
	const zh, en = "关卡", "Guanka"
	if svc == nil {
		return zh, en
	}
	name, err := svc.SystemName(ctx)
	name = strings.TrimSpace(name)
	if err != nil || name == "" {
		return zh, en
	}
	return name, name
}

func prototypeCSP(publicURL, prototypeURL string) string {
	frame := cspOrigin(publicURL)
	source := cspOrigin(prototypeURL)
	return "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval' " + source +
		"; style-src 'unsafe-inline' " + source +
		"; img-src 'self' " + source + " data: blob:; font-src 'self' " + source + " data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors " + frame
}

// cspOrigin is scheme://host, or 'none' when the address is missing or the
// candidate contains a character that could break the policy out of the header.
func cspOrigin(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "'none'"
	}
	candidate := parsed.Scheme + "://" + parsed.Host
	if strings.ContainsAny(candidate, " ;'\"") {
		return "'none'"
	}
	return candidate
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

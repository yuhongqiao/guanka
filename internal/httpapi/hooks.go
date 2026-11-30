package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func registerHooks(mux *http.ServeMux, deps Deps) {
	mux.HandleFunc("POST /hooks/{provider}/{repoId}", func(w http.ResponseWriter, r *http.Request) {
		serveHook(w, r, deps)
	})
}

func serveHook(w http.ResponseWriter, r *http.Request, deps Deps) {
	svc, err := deps.service()
	if err != nil {
		writeError(w, newError(http.StatusInternalServerError, ""))
		return
	}
	id, err := uuid.Parse(r.PathValue("repoId"))
	if err != nil {
		writeError(w, signatureError())
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var too *http.MaxBytesError
		if errors.As(err, &too) {
			writeError(w, newError(http.StatusRequestEntityTooLarge, "payload too large"))
			return
		}
		writeError(w, signatureError())
		return
	}
	target, err := svc.HookTarget(r.Context(), id)
	if errors.Is(err, app.ErrNotFound) {
		dummySignature(r.Header.Get("X-Hub-Signature-256"), body)
		writeError(w, signatureError())
		return
	}
	if err != nil {
		writeAppError(w, err)
		return
	}
	if !hookSignature(r.PathValue("provider"), target.Secret, r, body) {
		writeError(w, signatureError())
		return
	}
	if domain.ProjectAcceptsWrite(target.Status) != nil {
		writeError(w, &ErrorBody{status: http.StatusConflict, Err: ErrorInfo{Code: "PROJECT_NOT_ACTIVE", Message: "the project is paused or closed"}})
		return
	}
	ref := hookRef(body)
	if ref == "" || ref != "refs/heads/"+target.Branch {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, err := svc.SyncWebhook(r.Context(), id); err != nil {
		writeAppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func signatureError() *ErrorBody {
	return &ErrorBody{status: http.StatusUnauthorized, Err: ErrorInfo{Code: "INVALID_SIGNATURE", Message: "the signature does not match"}}
}

func writeAppError(w http.ResponseWriter, err error) {
	status := fail(context.Background(), err)
	body, ok := status.(*ErrorBody)
	if !ok {
		writeError(w, newError(http.StatusInternalServerError, ""))
		return
	}
	writeError(w, body)
}

func hookSignature(provider, secret string, r *http.Request, body []byte) bool {
	switch provider {
	case "github":
		return signed("sha256=", r.Header.Get("X-Hub-Signature-256"), secret, body)
	case "gitea":
		return signed("", r.Header.Get("X-Gitea-Signature"), secret, body)
	case "gitlab":
		return hmac.Equal([]byte(r.Header.Get("X-Gitlab-Token")), []byte(secret))
	default:
		return false
	}
}

func signed(prefix, header, secret string, body []byte) bool {
	header = strings.TrimSpace(header)
	if prefix != "" {
		if !strings.HasPrefix(header, prefix) {
			return false
		}
		header = header[len(prefix):]
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(header), []byte(expected))
}

func dummySignature(header string, body []byte) {
	mac := hmac.New(sha256.New, []byte("guanka-hook-dummy"))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	hmac.Equal([]byte(strings.TrimSpace(header)), []byte(expected))
}

func hookRef(body []byte) string {
	var payload struct {
		Ref string `json:"ref"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return payload.Ref
}

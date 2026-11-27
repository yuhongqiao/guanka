package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// wrap puts the logger on the request context, sets the security headers, and
// turns a panic into a JSON 500. NewErrorWithContext reads that logger so a 5xx
// can record the method and path without putting the cause in the response.
func wrap(logger *slog.Logger, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			logger.Error("panic",
				"method", r.Method,
				"path", r.URL.Path,
				"panic", fmt.Sprint(rec),
				"stack", string(debug.Stack()),
			)
			writeError(w, newError(http.StatusInternalServerError, ""))
		}()
		ctx := contextWithLogger(r.Context(), logger)
		ctx = context.WithValue(ctx, httpRequestKey{}, r)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func setSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
}

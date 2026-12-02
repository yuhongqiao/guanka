package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/domain"
)

func init() {
	// Lists are empty arrays, never null. This has to be set before huma builds
	// any schema, including the ones Register creates.
	huma.DefaultArrayNullable = false
	huma.NewError = newError
	huma.NewErrorWithContext = newErrorWithContext
}

// ErrorBody is the JSON body of every error response.
type ErrorBody struct {
	status int
	Err    ErrorInfo `json:"error"`
}

// ErrorInfo says what went wrong: Code is stable and meant for programs, Message is
// meant for people.
type ErrorInfo struct {
	Code    string              `json:"code" doc:"Stable error code, such as NOT_FOUND or PREVIOUS_PHASE_NOT_PASSED"`
	Message string              `json:"message" doc:"Human-readable explanation"`
	Details []*huma.ErrorDetail `json:"details,omitempty" doc:"Field-level problems, for validation errors"`
}

// Error returns the message so ErrorBody satisfies the error interface.
func (e *ErrorBody) Error() string { return e.Err.Message }

// GetStatus returns the HTTP status huma should write for this error.
func (e *ErrorBody) GetStatus() int { return e.status }

func newError(status int, msg string, errs ...error) huma.StatusError {
	if status >= 500 {
		return &ErrorBody{
			status: status,
			Err:    ErrorInfo{Code: "INTERNAL", Message: "internal server error"},
		}
	}
	body := &ErrorBody{status: status, Err: ErrorInfo{Code: codeForStatus(status), Message: publicMessage(status, msg)}}
	for _, err := range errs {
		// Only structured field errors are safe to show. A plain error often
		// carries a connection string or another internal detail.
		var detailer huma.ErrorDetailer
		if errors.As(err, &detailer) {
			if detail := detailer.ErrorDetail(); detail != nil {
				copied := *detail
				copied.Value = nil
				body.Err.Details = append(body.Err.Details, &copied)
			}
		}
	}
	return body
}

func newErrorWithContext(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
	if status >= 500 && ctx != nil {
		loggerFrom(ctx.Context()).Error("request failed",
			"method", ctx.Method(),
			"path", ctx.URL().Path,
			"status", status,
			"message", msg,
			"error", errors.Join(errs...),
		)
	}
	return newError(status, msg, errs...)
}

func publicMessage(status int, msg string) string {
	switch status {
	case http.StatusMethodNotAllowed:
		return "method not allowed"
	case http.StatusRequestEntityTooLarge:
		if msg == "" || msg == "validation failed" {
			return "payload too large"
		}
		return msg
	case http.StatusUnsupportedMediaType:
		return "unsupported media type"
	case http.StatusTooManyRequests:
		if msg == "" || msg == "validation failed" {
			return "too many requests"
		}
		return msg
	default:
		return msg
	}
}

func codeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return "VALIDATION_FAILED"
	case http.StatusUnauthorized:
		return "UNAUTHENTICATED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE"
	case http.StatusUnsupportedMediaType:
		return "UNSUPPORTED_MEDIA_TYPE"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	default:
		if status >= 500 {
			return "INTERNAL"
		}
		return "ERROR"
	}
}

// ViolationError turns a rule violation from the domain package into an API error:
// 403 when it is about who may act, 409 when it is about the current state.
func ViolationError(v *domain.Violation) huma.StatusError {
	status := http.StatusConflict
	switch v.Code {
	case domain.CodeOIDCStateInvalid, domain.CodeOIDCNonceInvalid, domain.CodeOIDCTokenInvalid:
		status = http.StatusUnauthorized
	case domain.CodeSMTPFailed:
		status = http.StatusUnprocessableEntity
	default:
		if v.IsPermission() {
			status = http.StatusForbidden
		}
	}
	body := &ErrorBody{status: status, Err: ErrorInfo{Code: string(v.Code), Message: v.Message}}
	if len(v.Details) > 0 {
		body.Err.Details = make([]*huma.ErrorDetail, 0, len(v.Details))
		for _, detail := range v.Details {
			body.Err.Details = append(body.Err.Details, &huma.ErrorDetail{Location: detail.Location, Message: detail.Message})
		}
	}
	return body
}

type loggerKey struct{}

func contextWithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

func loggerFrom(ctx context.Context) *slog.Logger {
	if ctx != nil {
		if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
			return logger
		}
	}
	return slog.Default()
}

package httpapi

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/domain"
)

func init() {
	// Every error the API returns, including huma's own validation errors, uses
	// ErrorBody. huma also documents this shape in the OpenAPI description, so the
	// web app's generated types match what the server really sends.
	huma.NewError = newError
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

func (e *ErrorBody) Error() string  { return e.Err.Message }
func (e *ErrorBody) GetStatus() int { return e.status }

func newError(status int, msg string, errs ...error) huma.StatusError {
	body := &ErrorBody{status: status, Err: ErrorInfo{Code: codeForStatus(status), Message: msg}}
	for _, err := range errs {
		if err == nil {
			continue
		}
		var detailer huma.ErrorDetailer
		if errors.As(err, &detailer) {
			body.Err.Details = append(body.Err.Details, detailer.ErrorDetail())
		} else {
			body.Err.Details = append(body.Err.Details, &huma.ErrorDetail{Message: err.Error()})
		}
	}
	return body
}

func codeForStatus(status int) string {
	switch {
	case status == http.StatusBadRequest, status == http.StatusUnprocessableEntity:
		return "VALIDATION_FAILED"
	case status == http.StatusUnauthorized:
		return "UNAUTHENTICATED"
	case status == http.StatusForbidden:
		return "FORBIDDEN"
	case status == http.StatusNotFound:
		return "NOT_FOUND"
	case status == http.StatusConflict:
		return "CONFLICT"
	case status >= 500:
		return "INTERNAL"
	default:
		return "ERROR"
	}
}

// ViolationError turns a rule violation from the domain package into an API error:
// 403 when it is about who may act, 409 when it is about the current state.
func ViolationError(v *domain.Violation) huma.StatusError {
	status := http.StatusConflict
	if v.IsPermission() {
		status = http.StatusForbidden
	}
	return &ErrorBody{status: status, Err: ErrorInfo{Code: string(v.Code), Message: v.Message}}
}

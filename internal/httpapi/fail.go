package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"guanka/internal/app"
	"guanka/internal/domain"
)

func fail(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var violation *domain.Violation
	if errors.As(err, &violation) {
		return ViolationError(violation)
	}
	var exists *app.AlreadyExistsError
	if errors.As(err, &exists) {
		return &ErrorBody{status: http.StatusConflict, Err: ErrorInfo{
			Code: "ALREADY_EXISTS", Message: "already exists",
			Details: []*huma.ErrorDetail{{Message: "already exists", Location: exists.Location}},
		}}
	}
	var invalid *app.ValidationError
	if errors.As(err, &invalid) {
		details := make([]*huma.ErrorDetail, 0, len(invalid.Fields))
		for _, field := range invalid.Fields {
			details = append(details, &huma.ErrorDetail{Message: field.Message, Location: field.Location})
		}
		return &ErrorBody{status: http.StatusUnprocessableEntity, Err: ErrorInfo{
			Code: "VALIDATION_FAILED", Message: "validation failed", Details: details,
		}}
	}
	switch {
	case errors.Is(err, app.ErrNotFound):
		return &ErrorBody{status: http.StatusNotFound, Err: ErrorInfo{Code: "NOT_FOUND", Message: "not found"}}
	case errors.Is(err, app.ErrConflict):
		return &ErrorBody{status: http.StatusConflict, Err: ErrorInfo{Code: "CONFLICT", Message: "this was changed by someone else; refresh and try again"}}
	case errors.Is(err, app.ErrUnauthenticated):
		return &ErrorBody{status: http.StatusUnauthorized, Err: ErrorInfo{Code: "UNAUTHENTICATED", Message: "sign in"}}
	case errors.Is(err, app.ErrInvalidCredentials):
		return &ErrorBody{status: http.StatusUnauthorized, Err: ErrorInfo{Code: "INVALID_CREDENTIALS", Message: "email or password is incorrect"}}
	case errors.Is(err, app.ErrAccountLocked):
		return &ErrorBody{status: http.StatusUnauthorized, Err: ErrorInfo{Code: "ACCOUNT_LOCKED", Message: "this account is locked; try again later"}}
	case errors.Is(err, app.ErrRateLimited):
		return &ErrorBody{status: http.StatusTooManyRequests, Err: ErrorInfo{Code: "RATE_LIMITED", Message: "too many requests"}}
	case errors.Is(err, app.ErrTooLarge):
		return &ErrorBody{status: http.StatusRequestEntityTooLarge, Err: ErrorInfo{Code: "PAYLOAD_TOO_LARGE", Message: "payload too large"}}
	case errors.Is(err, app.ErrInvalidSignature):
		return &ErrorBody{status: http.StatusUnauthorized, Err: ErrorInfo{Code: "INVALID_SIGNATURE", Message: "the signature does not match"}}
	case errors.Is(err, app.ErrSyncFailed):
		return &ErrorBody{status: http.StatusConflict, Err: ErrorInfo{Code: "SYNC_FAILED", Message: "the repository could not be fetched (" + app.SyncFailureReason(err) + ")"}}
	default:
		method, path := "", ""
		if request, _ := ctx.Value(httpRequestKey{}).(*http.Request); request != nil {
			method, path = request.Method, request.URL.Path
		}
		loggerFrom(ctx).Error("request failed", "method", method, "path", path, "error", err)
		return newError(http.StatusInternalServerError, "")
	}
}

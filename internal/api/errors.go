package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/apperr"
	"github.com/aaronlin0122/hako/internal/auth"
)

// Codes for failures the API finds itself, before or around a service call.
var (
	errAdminOrigin    = apperr.New(apperr.Forbidden, "admin_origin")
	errAdminHost      = apperr.New(apperr.Forbidden, "admin_host")
	errAdminOnly      = apperr.New(apperr.Forbidden, "admin_only")
	errSetupLocalOnly = apperr.New(apperr.Forbidden, "setup_local_only")
	errCannotWatch    = apperr.New(apperr.Forbidden, "cannot_watch_anime")
	errCannotRead     = apperr.New(apperr.Forbidden, "cannot_read_manga")

	// Huma's own failures: a malformed or invalid request, an unknown path.
	errBadRequest    = apperr.New(apperr.Incomplete, "bad_request")
	errInvalidInput  = apperr.New(apperr.Invalid, "invalid_input")
	errNotFound      = apperr.New(apperr.NotFound, "not_found")
	errTooLarge      = apperr.New(apperr.TooLarge, "too_large")
	errRequestFailed = apperr.New(apperr.Invalid, "request_failed")
)

// ErrorCode is one of the codes apperr defines; the schema lists them all so
// the web client knows every code it must have a message for.
type ErrorCode string

// Schema lists the codes as an enum.
func (ErrorCode) Schema(huma.Registry) *huma.Schema {
	codes := apperr.Codes()
	enum := make([]any, len(codes))
	for i, c := range codes {
		enum[i] = c
	}
	return &huma.Schema{Type: huma.TypeString, Enum: enum}
}

// Problem is every failed response: a code for the client to show in the
// person's language, and the values its message needs.
type Problem struct {
	Status int                 `json:"status"`
	Code   ErrorCode           `json:"code"`
	Params map[string]any      `json:"params,omitempty" doc:"Values for the message's placeholders"`
	Detail string              `json:"detail,omitempty" doc:"English detail of a malformed request, for debugging"`
	Errors []*huma.ErrorDetail `json:"errors,omitempty" doc:"Which inputs failed validation"`
}

func (p *Problem) Error() string { return string(p.Code) }

// GetStatus is the HTTP status.
func (p *Problem) GetStatus() int { return p.Status }

// ContentType marks it as problem JSON.
func (p *Problem) ContentType(ct string) string {
	if ct == "application/json" {
		return "application/problem+json"
	}
	return ct
}

func init() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		details := make([]*huma.ErrorDetail, 0, len(errs))
		for _, err := range errs {
			var d huma.ErrorDetailer
			switch {
			case errors.As(err, &d):
				details = append(details, d.ErrorDetail())
			case err != nil:
				details = append(details, &huma.ErrorDetail{Message: err.Error()})
			}
		}
		return &Problem{Status: status, Code: ErrorCode(humaCode(status).Code), Detail: msg, Errors: details}
	}
}

// humaCode names a failure huma found while reading a request.
func humaCode(status int) *apperr.Error {
	switch {
	case status == http.StatusBadRequest:
		return errBadRequest
	case status == http.StatusUnprocessableEntity:
		return errInvalidInput
	case status == http.StatusNotFound:
		return errNotFound
	case status == http.StatusRequestEntityTooLarge:
		return errTooLarge
	case status == http.StatusUnauthorized:
		return auth.ErrNotAuthenticated
	case status >= 500:
		return apperr.ErrInternal
	}
	return errRequestFailed
}

var statuses = map[apperr.Kind]int{
	apperr.Invalid:         http.StatusUnprocessableEntity,
	apperr.NotFound:        http.StatusNotFound,
	apperr.Conflict:        http.StatusConflict,
	apperr.Forbidden:       http.StatusForbidden,
	apperr.Unauthenticated: http.StatusUnauthorized,
	apperr.Gone:            http.StatusGone,
	apperr.TooMany:         http.StatusTooManyRequests,
	apperr.TooLarge:        http.StatusRequestEntityTooLarge,
	apperr.Incomplete:      http.StatusBadRequest,
	apperr.Unavailable:     http.StatusServiceUnavailable,
	apperr.Upstream:        http.StatusBadGateway,
	apperr.Internal:        http.StatusInternalServerError,
}

// Failure is a coded error inside a successful response, such as why a
// background job failed.
type Failure struct {
	Code   ErrorCode      `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func failure(e *apperr.Error) *Failure {
	if e == nil {
		return nil
	}
	return &Failure{Code: ErrorCode(e.Code), Params: e.Params}
}

// problem is the response for e.
func problem(e *apperr.Error) *Problem {
	return &Problem{Status: statuses[e.Kind], Code: ErrorCode(e.Code), Params: e.Params}
}

// toHTTP turns a service error into the response for it. Errors without a
// code are faults: they are logged and reported without detail.
func toHTTP(err error) error {
	if err == nil {
		return nil
	}
	e, ok := apperr.From(err)
	if !ok || e.Kind == apperr.Internal {
		// A person who left the page before the answer is no fault.
		if !errors.Is(err, context.Canceled) {
			slog.Error("request failed", "err", err)
		}
		e = apperr.ErrInternal
	}
	var locked *auth.LockedError
	if errors.As(err, &locked) {
		return huma.ErrorWithHeaders(problem(e), http.Header{"Retry-After": {strconv.Itoa(locked.Minutes(time.Now()) * 60)}})
	}
	return problem(e)
}

// writeErr ends a request in a middleware with e.
func (s *server) writeErr(ctx huma.Context, e *apperr.Error) {
	ctx.SetHeader("Content-Type", "application/problem+json")
	ctx.SetStatus(statuses[e.Kind])
	if err := json.NewEncoder(ctx.BodyWriter()).Encode(problem(e)); err != nil {
		slog.Warn("write error response", "err", err)
	}
}

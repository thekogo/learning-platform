// Package apierr is the single definition of the error envelope both the web
// API and the MCP tools speak:
//
//	{"error": {"code": "...", "message": "..."}}
//
// `code` is a stable machine string; `message` is written for whoever will
// read it — a human on the website, an Agent on the MCP endpoint.
package apierr

import "net/http"

// Stable error codes. Add to this list rather than inventing codes at the
// call site: the frontend and Agents both branch on them.
const (
	CodeUnauthenticated = "unauthenticated"
	CodeForbidden       = "forbidden"
	CodeNotFound        = "not_found"
	CodeValidation      = "validation_failed"
	CodeBadRequest      = "bad_request"
	CodeConflict        = "conflict"
	CodeInternal        = "internal_error"
	CodeUnavailable     = "unavailable"
)

// Error is an error that carries an API code and an HTTP status.
type Error struct {
	Code    string
	Message string
	Status  int
	// Detail is carried through to validation_rejections; it is never
	// serialised in the response.
	Detail map[string]any
	cause  error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.cause }

// Envelope is the wire shape of an error response.
type Envelope struct {
	Error Body `json:"error"`
}

// Body is the inner object of the error envelope.
type Body struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Response builds the wire shape for this error.
func (e *Error) Response() Envelope {
	return Envelope{Error: Body{Code: e.Code, Message: e.Message}}
}

// New builds an Error with an explicit status.
func New(status int, code, message string) *Error {
	return &Error{Code: code, Message: message, Status: status}
}

// Unauthenticated reports a missing or unusable credential.
func Unauthenticated(message string) *Error {
	return New(http.StatusUnauthorized, CodeUnauthenticated, message)
}

// Forbidden reports a credential that is valid but not entitled.
func Forbidden(message string) *Error {
	return New(http.StatusForbidden, CodeForbidden, message)
}

// NotFound reports something absent, or belonging to another Learner: the two
// are deliberately indistinguishable so ids cannot be probed.
func NotFound(message string) *Error {
	return New(http.StatusNotFound, CodeNotFound, message)
}

// BadRequest reports a malformed request.
func BadRequest(message string) *Error {
	return New(http.StatusBadRequest, CodeBadRequest, message)
}

// Conflict reports a request that collides with existing state.
func Conflict(message string) *Error {
	return New(http.StatusConflict, CodeConflict, message)
}

// Validation reports a content rule the submission broke. Rule and detail are
// what get written to validation_rejections.
func Validation(rule, message string, detail map[string]any) *Error {
	if detail == nil {
		detail = map[string]any{}
	}
	detail["rule"] = rule
	return &Error{
		Code:    CodeValidation,
		Message: message,
		Status:  http.StatusUnprocessableEntity,
		Detail:  detail,
	}
}

// Internal wraps an unexpected failure. The cause is kept for logging and
// never shown to the caller.
func Internal(cause error) *Error {
	return &Error{
		Code:    CodeInternal,
		Message: "Something went wrong on our side. The request was not applied; retry with the same client_request_id if you have one.",
		Status:  http.StatusInternalServerError,
		cause:   cause,
	}
}

// Unavailable reports a dependency the server cannot reach — in practice, a
// backend started with no DATABASE_URL.
func Unavailable(message string) *Error {
	return New(http.StatusServiceUnavailable, CodeUnavailable, message)
}

// From maps any error onto an *Error, defaulting to an internal error.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := err.(*Error); ok {
		return e
	}
	return Internal(err)
}

// Package failure defines errors that carry a stable code and a dictionary
// key. The code is for logs, tests and the exit-code mapping; the text shown
// to the user is translated from Key at the edge (internal/cli).
package failure

import "errors"

// Stable error codes. They are part of the observable contract and must not
// change once released.
const (
	CodeCLIUnknownAction  = "E_CLI_UNKNOWN_ACTION"
	CodeCLIUnknownSubject = "E_CLI_UNKNOWN_SUBJECT"
	CodeCLIUnknownFlag    = "E_CLI_UNKNOWN_FLAG"
	CodeCLIMissingAction  = "E_CLI_MISSING_ACTION"
	CodeCLIMissingValue   = "E_CLI_MISSING_VALUE"
)

// Error is a failure with a stable code, an i18n key and its parameters.
type Error struct {
	Code   string
	Key    string
	Params map[string]string
}

// New returns a failure error.
func New(code, key string, params map[string]string) *Error {
	return &Error{Code: code, Key: key, Params: params}
}

// Error implements the error interface. It returns the stable code, which is
// meant for logs and tests; user-facing text comes from the i18n dictionary.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code != "" {
		return e.Code
	}
	return e.Key
}

// Is reports whether err or any error it wraps is a *Error with the given code.
func Is(err error, code string) bool {
	var target *Error
	if !errors.As(err, &target) {
		return false
	}
	return target != nil && target.Code == code
}

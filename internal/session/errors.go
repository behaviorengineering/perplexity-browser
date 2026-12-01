package session

import (
	"errors"
	"fmt"
)

// Code is a stable machine-readable session error category.
type Code string

const (
	CodeInvalid            Code = "invalid"
	CodeUnavailable        Code = "unavailable"
	CodeNotFound           Code = "not_found"
	CodeFailedPrecondition Code = "failed_precondition"
)

// Error is a typed session failure.
type Error struct {
	Op   string
	Code Code
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	if e == nil {
		return "session: <nil>"
	}
	if e.Err != nil {
		return fmt.Sprintf("session.%s: %s: %v", e.Op, e.Msg, e.Err)
	}
	return fmt.Sprintf("session.%s: %s", e.Op, e.Msg)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// CodeOf returns the session code when err wraps *Error.
func CodeOf(err error) Code {
	var se *Error
	if errors.As(err, &se) && se != nil {
		return se.Code
	}
	return ""
}

func newErr(op string, code Code, msg string, err error) error {
	return &Error{Op: op, Code: code, Msg: msg, Err: err}
}

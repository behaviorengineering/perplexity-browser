package cdp

import (
	"errors"
	"fmt"
)

// Code is a stable machine-readable CDP client error category.
type Code string

const (
	CodeInvalid            Code = "invalid"
	CodeUnavailable        Code = "unavailable"
	CodeFailedPrecondition Code = "failed_precondition"
)

// Error is a typed CDP client failure.
type Error struct {
	Op   string
	Code Code
	Msg  string
	Err  error
}

func (e *Error) Error() string {
	if e == nil {
		return "cdp: <nil>"
	}
	if e.Err != nil {
		return fmt.Sprintf("cdp.%s: %s: %v", e.Op, e.Msg, e.Err)
	}
	return fmt.Sprintf("cdp.%s: %s", e.Op, e.Msg)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// CodeOf returns the CDP code when err wraps *Error.
func CodeOf(err error) Code {
	var ce *Error
	if errors.As(err, &ce) && ce != nil {
		return ce.Code
	}
	return ""
}

func newErr(op string, code Code, msg string, err error) error {
	return &Error{Op: op, Code: code, Msg: msg, Err: err}
}

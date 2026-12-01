package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"syscall"
)

type httpStatusError struct {
	code    int
	retry   bool
	message string
}

func (e *httpStatusError) Error() string {
	if e == nil {
		return "http status: <nil>"
	}
	if e.message != "" {
		return e.message
	}
	return http.StatusText(e.code)
}

func classifyHTTPStatus(code int) error {
	switch {
	case code == http.StatusOK:
		return nil
	case code == http.StatusTooManyRequests || code >= 500:
		return &httpStatusError{code: code, retry: true, message: http.StatusText(code)}
	default:
		return &httpStatusError{code: code, retry: false, message: http.StatusText(code)}
	}
}

func isRetryableHTTP(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var se *httpStatusError
	if errors.As(err, &se) {
		return se.retry
	}
	return isRetryableTransport(err)
}

func isRetryableTransport(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return true
	}
	return false
}

func isRetryableStart(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if errno == syscall.ENOENT || errno == syscall.EACCES || errno == syscall.EPERM ||
			errno == syscall.EINVAL || errno == syscall.ENOEXEC {
			return false
		}
		if errno == syscall.EAGAIN || errno == syscall.EINTR || errno == syscall.EBUSY ||
			errno == syscall.ETXTBSY {
			return true
		}
	}
	return true
}

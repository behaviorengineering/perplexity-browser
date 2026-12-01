package outbound

import (
	"context"
	"errors"
)

var (
	ErrContextRequired = errors.New("outbound: context is required")
	ErrMissingDeadline = errors.New("outbound: missing deadline")
)

// RequireBound fails closed when ctx is nil or has no deadline.
func RequireBound(ctx context.Context) error {
	if ctx == nil {
		return ErrContextRequired
	}
	if _, ok := ctx.Deadline(); !ok {
		return ErrMissingDeadline
	}
	return nil
}

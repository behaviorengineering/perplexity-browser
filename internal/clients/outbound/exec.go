package outbound

import (
	"context"
	"os/exec"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/circuitbreaker"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
)

var startBreaker = circuitbreaker.NewBuilder[any]().
	HandleIf(func(_ any, err error) bool { return isRetryableStart(err) }).
	WithFailureThreshold(5).
	WithDelay(30 * time.Second).
	Build()

var startRetry = retrypolicy.NewBuilder[any]().
	HandleIf(func(_ any, err error) bool { return isRetryableStart(err) }).
	WithBackoff(100*time.Millisecond, time.Second).
	WithJitterFactor(0.2).
	WithMaxRetries(2).
	ReturnLastFailure().
	Build()

// StartProcess starts cmd under retry and a circuit breaker. Callers MUST pass
// a context with a deadline. The process is left running on success.
func StartProcess(ctx context.Context, cmd *exec.Cmd) error {
	if err := RequireBound(ctx); err != nil {
		return err
	}
	if cmd == nil {
		return ErrContextRequired
	}
	return failsafe.With(startBreaker, startRetry).WithContext(ctx).Run(func() error {
		return cmd.Start()
	})
}

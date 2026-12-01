package outbound

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
)

var (
	ErrClientRequired  = errors.New("outbound: HTTP client is required")
	ErrRequestRequired = errors.New("outbound: HTTP method and URL are required")
)

// ProbeOK GETs url until HTTP 200 or the caller deadline. Local wait-until-ready
// hops skip a circuit breaker so connection-refused during process start is retried.
func ProbeOK(ctx context.Context, client *http.Client, method, rawURL string) error {
	if err := RequireBound(ctx); err != nil {
		return err
	}
	if client == nil {
		return ErrClientRequired
	}
	if method == "" || rawURL == "" {
		return ErrRequestRequired
	}
	deadline, _ := ctx.Deadline()
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return context.DeadlineExceeded
	}

	retry := retrypolicy.NewBuilder[any]().
		HandleIf(func(_ any, err error) bool { return isRetryableHTTP(err) }).
		WithBackoff(400*time.Millisecond, 2*time.Second).
		WithJitterFactor(0.2).
		WithMaxAttempts(-1).
		WithMaxDuration(remaining).
		ReturnLastFailure().
		Build()

	return failsafe.With(retry).WithContext(ctx).Run(func() error {
		req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		return classifyHTTPStatus(resp.StatusCode)
	})
}

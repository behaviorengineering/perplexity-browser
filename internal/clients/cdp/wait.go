package cdp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/behaviorengineering/perplexity-browser/internal/clients/outbound"
)

// WaitReady polls CDP /json/version until HTTP 200 or ctx ends.
// Callers MUST supply a deadline.
func WaitReady(ctx context.Context, cdpURL string) error {
	if err := outbound.RequireBound(ctx); err != nil {
		if errors.Is(err, outbound.ErrContextRequired) {
			return newErr("WaitReady", CodeInvalid, "context is required", err)
		}
		return newErr("WaitReady", CodeFailedPrecondition, "missing deadline", err)
	}
	client := &http.Client{}
	checkURL := strings.TrimRight(cdpURL, "/") + "/json/version"
	if err := outbound.ProbeOK(ctx, client, http.MethodGet, checkURL); err != nil {
		if errors.Is(err, outbound.ErrContextRequired) || errors.Is(err, outbound.ErrClientRequired) || errors.Is(err, outbound.ErrRequestRequired) {
			return newErr("WaitReady", CodeInvalid, "probe", err)
		}
		return newErr("WaitReady", CodeUnavailable, "CDP not ready", err)
	}
	return nil
}

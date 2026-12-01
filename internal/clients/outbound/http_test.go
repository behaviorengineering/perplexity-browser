package outbound

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequireBound(t *testing.T) {
	t.Parallel()
	if err := RequireBound(nil); !errors.Is(err, ErrContextRequired) {
		t.Fatalf("nil ctx: %v", err)
	}
	if err := RequireBound(context.Background()); !errors.Is(err, ErrMissingDeadline) {
		t.Fatalf("no deadline: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := RequireBound(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestProbeOK(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/json/version" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := ProbeOK(ctx, srv.Client(), http.MethodGet, srv.URL+"/json/version"); err != nil {
		t.Fatalf("ProbeOK: %v", err)
	}
}

func TestProbeOKMissingDeadline(t *testing.T) {
	t.Parallel()
	err := ProbeOK(context.Background(), &http.Client{}, http.MethodGet, "http://127.0.0.1:9")
	if !errors.Is(err, ErrMissingDeadline) {
		t.Fatalf("got %v", err)
	}
}

func TestProbeOKTimeout(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := ProbeOK(ctx, srv.Client(), http.MethodGet, srv.URL)
	if err == nil {
		t.Fatal("expected timeout or retry exhaustion")
	}
}

func TestProbeOKAbortsNotFound(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	err := ProbeOK(ctx, srv.Client(), http.MethodGet, srv.URL)
	if err == nil {
		t.Fatal("expected 404 error")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("retried 404 too long: %v", time.Since(start))
	}
}

func TestClassifyHTTPStatus(t *testing.T) {
	t.Parallel()
	if err := classifyHTTPStatus(http.StatusOK); err != nil {
		t.Fatal(err)
	}
	if !isRetryableHTTP(classifyHTTPStatus(http.StatusServiceUnavailable)) {
		t.Fatal("503 should retry")
	}
	if isRetryableHTTP(classifyHTTPStatus(http.StatusNotFound)) {
		t.Fatal("404 should not retry")
	}
}

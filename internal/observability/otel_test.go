package observability

import (
	"testing"
)

func TestStripOTLPScheme(t *testing.T) {
	t.Parallel()
	if got := stripOTLPScheme("http://127.0.0.1:4318"); got != "127.0.0.1:4318" {
		t.Fatalf("got %q", got)
	}
	if got := stripOTLPScheme("https://otel.example:4318"); got != "otel.example:4318" {
		t.Fatalf("got %q", got)
	}
}

func TestOTLPEndpointPrefersProjectEnv(t *testing.T) {
	t.Setenv("PERPLEXITY_BROWSER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://other:4318")
	if got := otlpEndpoint(); got != "127.0.0.1:4318" {
		t.Fatalf("got %q", got)
	}
}

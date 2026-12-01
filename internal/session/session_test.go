package session

import (
	"fmt"
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
)

func TestIsTargetClosed(t *testing.T) {
	if !isTargetClosed(fmt.Errorf("playwright: target closed: Target page, context or browser has been closed")) {
		t.Fatal("expected target closed")
	}
	if isTargetClosed(fmt.Errorf("compose textbox not found")) {
		t.Fatal("unexpected")
	}
	if isTargetClosed(nil) {
		t.Fatal("nil")
	}
}

func TestInferLoggedIn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		sig  loginSignals
		want bool
	}{
		{
			name: "compose on home is signed in",
			sig:  loginSignals{URL: "https://www.perplexity.ai/", ComposeCount: 1},
			want: true,
		},
		{
			name: "login path stays logged out",
			sig:  loginSignals{URL: "https://www.perplexity.ai/login", ComposeCount: 1},
			want: false,
		},
		{
			name: "bot wall stays logged out",
			sig:  loginSignals{URL: "https://www.perplexity.ai/", BotWall: true, ComposeCount: 1},
			want: false,
		},
		{
			name: "empty home fail closed",
			sig:  loginSignals{URL: "https://www.perplexity.ai/"},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := inferLoggedIn(tc.sig); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestAuthPathDetection(t *testing.T) {
	cases := []struct {
		url  string
		auth bool
	}{
		{"https://www.perplexity.ai/?login-source=signupButton&login-new=false", false},
		{"https://www.perplexity.ai/", false},
		{"https://www.perplexity.ai/login", true},
		{"https://www.perplexity.ai/signin", true},
		{"https://www.perplexity.ai/auth/callback", true},
	}
	for _, tc := range cases {
		got := perplexity.AuthPath(tc.url)
		if got != tc.auth {
			t.Fatalf("%s: got auth=%v want %v", tc.url, got, tc.auth)
		}
	}
}

func TestNeedsPerplexityHome(t *testing.T) {
	t.Parallel()
	cases := []struct {
		url  string
		want bool
	}{
		{"", true},
		{"about:blank", true},
		{"ABOUT:BLANK", true},
		{"chrome://newtab/", true},
		{"https://www.google.com/", true},
		{"https://www.perplexity.ai/", false},
		{"https://www.perplexity.ai/search/foo", false},
		{"https://www.perplexity.ai/login", false},
	}
	for _, tc := range cases {
		if got := needsPerplexityHome(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

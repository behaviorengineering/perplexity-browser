package perplexity_test

import (
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/perplexity"
)

func TestNormalizeMode(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", perplexity.ModeSearch, false},
		{"  ", perplexity.ModeSearch, false},
		{"search", perplexity.ModeSearch, false},
		{"SEARCH", perplexity.ModeSearch, false},
		{"deep", perplexity.ModeDeep, false},
		{"Deep", perplexity.ModeDeep, false},
		{"computer", "", true},
	}
	for _, tc := range cases {
		got, err := perplexity.NormalizeMode(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("in=%q: expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("in=%q: unexpected error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("in=%q: got %q want %q", tc.in, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	s, trunc := perplexity.Truncate("hello", 10)
	if trunc || s != "hello" {
		t.Fatalf("got %q trunc=%v", s, trunc)
	}
	s, trunc = perplexity.Truncate("abcdefghijklmnop", 5)
	if !trunc || !containsPrefix(s, "abcde") {
		t.Fatalf("got %q trunc=%v", s, trunc)
	}
}

func TestProjectDialogFieldPattern(t *testing.T) {
	cases := []struct {
		s    string
		want bool
	}{
		{"Project description", true},
		{"Describe what this project is for", true},
		{"Ask anything…", false},
		{"New collection", true},
	}
	for _, tc := range cases {
		got := perplexity.ProjectDialogFieldPattern.MatchString(tc.s)
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.s, got, tc.want)
		}
	}
}

func TestNewThreadButtonNamesAvoidBareNew(t *testing.T) {
	for _, name := range perplexity.NewThreadButtonNames {
		if name == "New" {
			t.Fatal(`bare "New" must not be in NewThreadButtonNames (opens Collections/Projects)`)
		}
	}
}

func TestErrUIChanged(t *testing.T) {
	err := &perplexity.ErrUIChanged{Op: "mode", Msg: "missing"}
	if err.Error() == "" {
		t.Fatal("empty error")
	}
}

func TestDeepResearchMenuPattern(t *testing.T) {
	cases := []struct {
		s    string
		want bool
	}{
		{"Deep Research", true},
		{"Deep research", true},
		{"deep research", true},
		{"Model Council", false},
		{"Plan mode", false},
	}
	for _, tc := range cases {
		got := perplexity.DeepResearchMenuPattern.MatchString(tc.s)
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.s, got, tc.want)
		}
	}
}

func TestModalityUseButtonPattern(t *testing.T) {
	if !perplexity.ModalityUseButtonPattern.MatchString("Use") {
		t.Fatal("Use should match")
	}
	if perplexity.ModalityUseButtonPattern.MatchString("Reuse") {
		t.Fatal("Reuse should not match ^use$")
	}
}

func TestPlanHomeNavigation(t *testing.T) {
	const warm = "https://www.google.com"
	const base = "https://www.perplexity.ai"
	idle := perplexity.HomeNav{}
	gotoOnly := perplexity.HomeNav{Goto: true}
	cold := perplexity.HomeNav{Warmup: true, Goto: true, Reload: true}
	fromWarm := perplexity.HomeNav{Goto: true, Reload: true}
	cases := []struct {
		name string
		cur  string
		want perplexity.HomeNav
	}{
		{name: "home compose stays put", cur: "https://www.perplexity.ai/", want: idle},
		{name: "home without slash", cur: "https://www.perplexity.ai", want: idle},
		{name: "home with query stays put", cur: "https://www.perplexity.ai/?login-source=signupButton", want: idle},
		{name: "login wall left alone", cur: "https://www.perplexity.ai/login", want: idle},
		{name: "thread hops home without reload", cur: "https://www.perplexity.ai/search/abc", want: gotoOnly},
		{name: "blank is cold", cur: "about:blank", want: cold},
		{name: "chrome newtab is cold", cur: "chrome://newtab/", want: cold},
		{name: "warmup host skips extra hop", cur: "https://www.google.com/", want: fromWarm},
		{name: "other site is cold", cur: "https://example.com/", want: cold},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := perplexity.PlanHomeNavigation(tc.cur, warm, base)
			if got != tc.want {
				t.Fatalf("cur=%q: got %+v want %+v", tc.cur, got, tc.want)
			}
		})
	}
}

func TestAuthPath(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://www.perplexity.ai/", false},
		{"https://www.perplexity.ai/?login-source=signupButton", false},
		{"https://www.perplexity.ai/login", true},
		{"https://www.perplexity.ai/signin", true},
		{"https://www.perplexity.ai/auth/callback", true},
	}
	for _, tc := range cases {
		if got := perplexity.AuthPath(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestOnHome(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"https://www.perplexity.ai/", true},
		{"https://www.perplexity.ai", true},
		{"https://www.perplexity.ai/?q=1", true},
		{"https://www.perplexity.ai/search/abc", false},
		{"https://www.perplexity.ai/login", false},
		{"about:blank", false},
	}
	for _, tc := range cases {
		if got := perplexity.OnHome(tc.url); got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.url, got, tc.want)
		}
	}
}

func TestShouldWarmup(t *testing.T) {
	const warm = "https://www.google.com"
	const base = "https://www.perplexity.ai"
	cases := []struct {
		cur  string
		want bool
	}{
		{"", true},
		{"about:blank", true},
		{"chrome://newtab/", true},
		{"https://www.google.com/", false},
		{"https://www.google.com.au/search?q=x", false},
		{"https://www.perplexity.ai/", false},
		{"https://www.perplexity.ai/search/abc", false},
		{"https://example.com/", true},
	}
	for _, tc := range cases {
		got := perplexity.ShouldWarmup(tc.cur, warm, base)
		if got != tc.want {
			t.Fatalf("cur=%q: got %v want %v", tc.cur, got, tc.want)
		}
	}
	if perplexity.ShouldWarmup("about:blank", "", base) {
		t.Fatal("empty warmup should disable")
	}
}

func containsPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}

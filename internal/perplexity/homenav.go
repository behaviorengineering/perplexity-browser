package perplexity

import "strings"

// HomeNav is the navigation Search should take before compose.
type HomeNav struct {
	Warmup bool
	Goto   bool
	Reload bool
}

// Idle reports whether the tab should be left alone.
func (n HomeNav) Idle() bool {
	return !n.Warmup && !n.Goto && !n.Reload
}

// PlanHomeNavigation decides whether Search may type into the current compose
// box instead of sending the tab home and reloading.
func PlanHomeNavigation(currentURL, warmupURL, baseURL string) HomeNav {
	if AuthPath(currentURL) {
		return HomeNav{}
	}
	if OnHome(currentURL) {
		return HomeNav{}
	}
	if OnSite(currentURL) {
		return HomeNav{Goto: true}
	}
	return HomeNav{
		Warmup: ShouldWarmup(currentURL, warmupURL, baseURL),
		Goto:   true,
		Reload: true,
	}
}

// OnSite reports whether url is already on perplexity.ai.
func OnSite(url string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(url)), "perplexity.ai")
}

// OnHome reports whether url is Perplexity home (not a thread or auth wall).
func OnHome(url string) bool {
	if !OnSite(url) || AuthPath(url) {
		return false
	}
	path := urlPath(url)
	path = strings.TrimSuffix(path, "/")
	return path == ""
}

// AuthPath reports a login / sign-in / auth URL path (query flags ignored).
func AuthPath(url string) bool {
	path := stripQueryHash(url)
	return strings.Contains(path, "/login") ||
		strings.Contains(path, "/signin") ||
		strings.Contains(path, "/auth/")
}

func stripQueryHash(url string) string {
	u := strings.ToLower(strings.TrimSpace(url))
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	if i := strings.Index(u, "#"); i >= 0 {
		u = u[:i]
	}
	return u
}

func urlPath(url string) string {
	s := stripQueryHash(url)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		return s[i:]
	}
	return "/"
}

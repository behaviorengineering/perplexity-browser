package session

import (
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/config"
	"github.com/behaviorengineering/perplexity-browser/internal/result"
)

func TestApplyNeedLoginMessages(t *testing.T) {
	t.Parallel()
	m := testManager(config.Config{SessionID: "test", UserDataDir: t.TempDir()})
	out := result.Session{}
	m.applyNeedLoginLocked(&out)
	if out.Status != result.StatusNeedLogin {
		t.Fatalf("status %q", out.Status)
	}
	if out.Message != msgNeedLogin {
		t.Fatalf("message %q", out.Message)
	}

	m.cfg.CDPURL = "http://127.0.0.1:9222"
	out = result.Session{}
	m.applyNeedLoginLocked(&out)
	if out.Message != msgCDPNeedLogin {
		t.Fatalf("cdp message %q", out.Message)
	}
}

package mcptools

import (
	"testing"

	"github.com/behaviorengineering/perplexity-browser/internal/result"
	"github.com/behaviorengineering/perplexity-browser/internal/session"
)

func TestMapTurnKeepsNeedLogin(t *testing.T) {
	t.Parallel()
	in := result.Turn{Base: result.Base{Status: result.StatusNeedLogin, Message: "sign in"}}
	got := mapTurn(in, nil)
	if got.Status != result.StatusNeedLogin {
		t.Fatalf("status %q", got.Status)
	}
}

func TestMapTurnMapsDomainError(t *testing.T) {
	t.Parallel()
	err := &session.Error{Op: "Research", Code: session.CodeInvalid, Msg: "prompt is required"}
	got := mapTurn(result.Turn{}, err)
	if got.Status != result.StatusError {
		t.Fatalf("status %q", got.Status)
	}
	if got.Message == "" {
		t.Fatal("empty message")
	}
}

func TestMapSessionBusyStaysValue(t *testing.T) {
	t.Parallel()
	in := result.Session{Base: result.Base{Status: result.StatusBusy, Busy: true}}
	got := mapSession(in, nil)
	if got.Status != result.StatusBusy || !got.Busy {
		t.Fatalf("%+v", got)
	}
}

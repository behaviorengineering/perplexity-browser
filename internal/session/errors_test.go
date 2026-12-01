package session

import (
	"errors"
	"io"
	"testing"
)

func TestCodeOf(t *testing.T) {
	t.Parallel()
	err := newErr("Save", CodeUnavailable, "mkdir", io.ErrClosedPipe)
	if CodeOf(err) != CodeUnavailable {
		t.Fatalf("CodeOf=%q", CodeOf(err))
	}
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal("cause not reachable via errors.Is")
	}
	if CodeOf(errors.New("plain")) != "" {
		t.Fatal("plain error should have empty code")
	}
}

package outbound

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestStartProcessTrue(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.Command("/usr/bin/true")
	if err := StartProcess(ctx, cmd); err != nil {
		t.Fatalf("StartProcess: %v", err)
	}
	_ = cmd.Wait()
}

func TestStartProcessMissingBinary(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.Command("/no/such/perplexity-browser-chrome")
	err := StartProcess(ctx, cmd)
	if err == nil {
		t.Fatal("expected start error")
	}
}

func TestStartProcessMissingDeadline(t *testing.T) {
	t.Parallel()
	err := StartProcess(context.Background(), exec.Command("/usr/bin/true"))
	if err == nil {
		t.Fatal("expected missing deadline")
	}
}

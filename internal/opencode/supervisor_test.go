package opencode

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func requireOpenCodeBinary(t *testing.T) string {
	t.Helper()

	bin, err := exec.LookPath("opencode")
	if err != nil {
		t.Skip("opencode binary not installed")
	}
	return bin
}

func TestSupervisorStartsAndStops(t *testing.T) {
	bin := requireOpenCodeBinary(t)
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	supervisor := NewSupervisor(logger, Config{
		Binary:   bin,
		Host:     "127.0.0.1",
		Port:     0,
		Username: "autolab",
		Password: "pw",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := supervisor.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}
	if !strings.HasPrefix(supervisor.BaseURL(), "http://127.0.0.1:") {
		t.Fatalf("unexpected base URL: %s", supervisor.BaseURL())
	}
	if err := supervisor.Stop(); err != nil {
		t.Fatalf("Stop returned error: %v", err)
	}
}

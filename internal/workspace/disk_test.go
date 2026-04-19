package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestComputeDiskUsage(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.bin"), make([]byte, 1024), 0o644); err != nil {
		t.Fatalf("write a.bin: %v", err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.bin"), make([]byte, 2048), 0o644); err != nil {
		t.Fatalf("write b.bin: %v", err)
	}

	usage, err := ComputeDiskUsage(context.Background(), root)
	if err != nil {
		t.Fatalf("ComputeDiskUsage returned error: %v", err)
	}
	if usage.TotalBytes < 3072 {
		t.Fatalf("expected >=3072 bytes, got %d", usage.TotalBytes)
	}
	if usage.FileCount < 2 {
		t.Fatalf("expected at least 2 files, got %d", usage.FileCount)
	}
}

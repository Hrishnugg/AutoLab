package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStoreReadURIReadsWithinRoot(t *testing.T) {
	root := t.TempDir()
	store := NewLocalStore(root)

	uri, err := store.Save(context.Background(), "runs/test.json", []byte(`{"ok":true}`))
	if err != nil {
		t.Fatalf("save artifact: %v", err)
	}

	data, resolvedPath, err := store.ReadURI(context.Background(), uri)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("unexpected artifact content: %s", string(data))
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		resolvedRoot = root
	}
	if !strings.HasPrefix(resolvedPath, resolvedRoot) {
		t.Fatalf("expected resolved path under root %s, got %s", resolvedRoot, resolvedPath)
	}
}

func TestLocalStoreReadURIRejectsPathEscape(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	outsidePath := filepath.Join(outsideDir, "escape.txt")
	if err := os.WriteFile(outsidePath, []byte("escape"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	store := NewLocalStore(root)
	_, _, err := store.ReadURI(context.Background(), "file://"+outsidePath)
	if err == nil {
		t.Fatal("expected path escape error")
	}
	if !strings.Contains(err.Error(), "escapes configured root") {
		t.Fatalf("expected path escape error, got %v", err)
	}
}

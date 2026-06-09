package workspace

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExportSnapshotRejectsWorkspaceOutsideResearchRoot(t *testing.T) {
	researchRoot := t.TempDir()
	otherRoot := t.TempDir()

	_, err := ExportSnapshot(context.Background(), researchRoot, otherRoot, SnapshotOptions{})
	if err == nil || !strings.Contains(err.Error(), "escapes research root") {
		t.Fatalf("expected research-root escape error, got %v", err)
	}
}

func TestExportSnapshotSkipsSymlinksAndPrioritizesFiles(t *testing.T) {
	researchRoot := t.TempDir()
	workspaceRoot := filepath.Join(researchRoot, "thread-1", "exp-1")
	if err := os.MkdirAll(filepath.Join(workspaceRoot, "outputs"), 0o755); err != nil {
		t.Fatalf("mkdir outputs: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspaceRoot, "context"), 0o755); err != nil {
		t.Fatalf("mkdir context: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspaceRoot, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workspaceRoot, ".venv"), 0o755); err != nil {
		t.Fatalf("mkdir .venv: %v", err)
	}

	files := map[string]string{
		"AGENTS.md":                     "agents contents",
		"scratchpad.md":                 "scratchpad contents",
		"outputs/result.txt":            "output contents",
		"context/context_manifest.json": `{"ok":true}`,
		"notes.md":                      "notes contents",
		".git/config":                   "should be skipped",
		".venv/pyvenv.cfg":              "should be skipped",
	}
	for relPath, body := range files {
		path := filepath.Join(workspaceRoot, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", relPath, err)
		}
	}

	outsideFile := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outsideFile, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(workspaceRoot, "outside-link.txt")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks unavailable on this host (needs Developer Mode or admin): %v", err)
		}
		t.Fatalf("symlink outside-link.txt: %v", err)
	}

	snapshot, err := ExportSnapshot(context.Background(), researchRoot, workspaceRoot, SnapshotOptions{})
	if err != nil {
		t.Fatalf("ExportSnapshot returned error: %v", err)
	}

	joinedTree := strings.Join(snapshot.Tree, "\n")
	if strings.Contains(joinedTree, ".git/config") || strings.Contains(joinedTree, ".venv/pyvenv.cfg") || strings.Contains(joinedTree, "outside-link.txt") {
		t.Fatalf("unexpected skipped path in tree: %v", snapshot.Tree)
	}
	if len(snapshot.Files) < 4 {
		t.Fatalf("expected prioritized snapshot files, got %+v", snapshot.Files)
	}
	gotOrder := []string{
		snapshot.Files[0].Path,
		snapshot.Files[1].Path,
		snapshot.Files[2].Path,
		snapshot.Files[3].Path,
	}
	wantOrder := []string{
		"AGENTS.md",
		"scratchpad.md",
		"outputs/result.txt",
		"context/context_manifest.json",
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("snapshot priority %d mismatch: got %q want %q", i, gotOrder[i], wantOrder[i])
		}
	}
}

func TestExportSnapshotTruncatesFilesAndSkipsBinary(t *testing.T) {
	researchRoot := t.TempDir()
	workspaceRoot := filepath.Join(researchRoot, "thread-1", "exp-1")
	if err := os.MkdirAll(workspaceRoot, 0o755); err != nil {
		t.Fatalf("mkdir workspace root: %v", err)
	}

	largeText := strings.Repeat("a", 128)
	if err := os.WriteFile(filepath.Join(workspaceRoot, "AGENTS.md"), []byte(largeText), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workspaceRoot, "binary.bin"), []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatalf("write binary.bin: %v", err)
	}

	snapshot, err := ExportSnapshot(context.Background(), researchRoot, workspaceRoot, SnapshotOptions{
		MaxFileBytes:  16,
		MaxTotalBytes: 16,
	})
	if err != nil {
		t.Fatalf("ExportSnapshot returned error: %v", err)
	}
	if len(snapshot.Files) != 1 {
		t.Fatalf("expected one text snapshot file, got %+v", snapshot.Files)
	}
	if !snapshot.Files[0].Truncated || snapshot.Files[0].BytesIncluded != 16 || snapshot.BytesIncluded != 16 {
		t.Fatalf("unexpected truncation metadata: %+v %+v", snapshot.Files[0], snapshot)
	}
	if strings.Contains(snapshot.Files[0].Path, "binary.bin") {
		t.Fatalf("binary file should not be included in snapshot files: %+v", snapshot.Files)
	}
}

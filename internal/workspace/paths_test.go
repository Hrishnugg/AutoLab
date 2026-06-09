package workspace

import (
	"path/filepath"
	"testing"
)

func TestLayoutForExperiment(t *testing.T) {
	root := filepath.Join(t.TempDir(), "research", "autolab")
	layout, err := LayoutForExperiment(root, "thread-abc", "exp-xyz")
	if err != nil {
		t.Fatalf("LayoutForExperiment returned error: %v", err)
	}

	if layout.Root != filepath.Join(root, "thread-abc", "exp-xyz") {
		t.Fatalf("unexpected root %q", layout.Root)
	}
	if layout.GitRoot != layout.Root {
		t.Fatalf("git root should equal workspace root, got %q", layout.GitRoot)
	}
	if layout.Outputs != filepath.Join(layout.Root, "outputs") {
		t.Fatalf("outputs dir mismatch: %q", layout.Outputs)
	}
	if layout.Logs != filepath.Join(layout.Root, "logs") {
		t.Fatalf("logs dir mismatch: %q", layout.Logs)
	}
	if layout.Context != filepath.Join(layout.Root, "context") {
		t.Fatalf("context dir mismatch: %q", layout.Context)
	}
	if layout.Venv != filepath.Join(layout.Root, ".venv") {
		t.Fatalf("venv dir mismatch: %q", layout.Venv)
	}
	if layout.AgentsFile != filepath.Join(layout.Root, "AGENTS.md") {
		t.Fatalf("AGENTS.md mismatch: %q", layout.AgentsFile)
	}
	if layout.OpenCodeFile != filepath.Join(layout.Root, "opencode.json") {
		t.Fatalf("opencode.json mismatch: %q", layout.OpenCodeFile)
	}
	if layout.ContextManifestFile != filepath.Join(layout.Context, "context_manifest.json") {
		t.Fatalf("context manifest mismatch: %q", layout.ContextManifestFile)
	}
	if layout.SourceFile != filepath.Join(layout.Context, "source.json") {
		t.Fatalf("source.json mismatch: %q", layout.SourceFile)
	}
	if layout.PaperFile != filepath.Join(layout.Context, "paper.pdf") {
		t.Fatalf("paper.pdf mismatch: %q", layout.PaperFile)
	}
	if layout.ReferenceRepoDir != filepath.Join(layout.Context, "reference_repo") {
		t.Fatalf("reference repo dir mismatch: %q", layout.ReferenceRepoDir)
	}
}

func TestLayoutForExperimentRejectsUnsafeInputs(t *testing.T) {
	validRoot := filepath.Join(t.TempDir(), "research", "autolab")
	for _, tc := range []struct {
		name         string
		researchRoot string
		threadID     string
		experimentID string
	}{
		{name: "empty root", researchRoot: "", threadID: "thread-1", experimentID: "exp-1"},
		{name: "relative root", researchRoot: "relative/root", threadID: "thread-1", experimentID: "exp-1"},
		{name: "empty thread", researchRoot: validRoot, threadID: "", experimentID: "exp-1"},
		{name: "empty experiment", researchRoot: validRoot, threadID: "thread-1", experimentID: ""},
		{name: "dot thread", researchRoot: validRoot, threadID: ".", experimentID: "exp-1"},
		{name: "parent thread", researchRoot: validRoot, threadID: "../thread", experimentID: "exp-1"},
		{name: "thread with slash", researchRoot: validRoot, threadID: "thread/1", experimentID: "exp-1"},
		{name: "experiment with slash", researchRoot: validRoot, threadID: "thread-1", experimentID: "exp/1"},
		{name: "absolute experiment", researchRoot: validRoot, threadID: "thread-1", experimentID: "/exp-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := LayoutForExperiment(tc.researchRoot, tc.threadID, tc.experimentID); err == nil {
				t.Fatalf("expected validation error for %+v", tc)
			}
		})
	}
}

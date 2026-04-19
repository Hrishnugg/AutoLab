package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Layout struct {
	Root                string
	GitRoot             string
	Venv                string
	Outputs             string
	Logs                string
	Context             string
	AgentsFile          string
	OpenCodeFile        string
	Scratchpad          string
	RequirementsFile    string
	ContextManifestFile string
	SourceFile          string
	PaperFile           string
	FullTextFile        string
	ReferenceRepoDir    string
}

func LayoutForExperiment(researchRoot, threadID, experimentID string) (Layout, error) {
	root := strings.TrimSpace(researchRoot)
	if root == "" {
		return Layout{}, fmt.Errorf("research root is required")
	}
	if !filepath.IsAbs(root) {
		return Layout{}, fmt.Errorf("research root must be absolute")
	}
	if err := validateIDSegment("thread id", threadID); err != nil {
		return Layout{}, err
	}
	if err := validateIDSegment("experiment id", experimentID); err != nil {
		return Layout{}, err
	}

	root = filepath.Clean(root)
	workspaceRoot := filepath.Join(root, threadID, experimentID)
	contextRoot := filepath.Join(workspaceRoot, "context")

	return Layout{
		Root:                workspaceRoot,
		GitRoot:             workspaceRoot,
		Venv:                filepath.Join(workspaceRoot, ".venv"),
		Outputs:             filepath.Join(workspaceRoot, "outputs"),
		Logs:                filepath.Join(workspaceRoot, "logs"),
		Context:             contextRoot,
		AgentsFile:          filepath.Join(workspaceRoot, "AGENTS.md"),
		OpenCodeFile:        filepath.Join(workspaceRoot, "opencode.json"),
		Scratchpad:          filepath.Join(workspaceRoot, "scratchpad.md"),
		RequirementsFile:    filepath.Join(workspaceRoot, "requirements.txt"),
		ContextManifestFile: filepath.Join(contextRoot, "context_manifest.json"),
		SourceFile:          filepath.Join(contextRoot, "source.json"),
		PaperFile:           filepath.Join(contextRoot, "paper.pdf"),
		FullTextFile:        filepath.Join(contextRoot, "full_text.txt"),
		ReferenceRepoDir:    filepath.Join(contextRoot, "reference_repo"),
	}, nil
}

func validateIDSegment(label, value string) error {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return fmt.Errorf("%s is required", label)
	case value == "." || value == "..":
		return fmt.Errorf("%s must not be %q", label, value)
	case filepath.IsAbs(value):
		return fmt.Errorf("%s must not be absolute", label)
	case strings.ContainsAny(value, `/\`):
		return fmt.Errorf("%s must not contain path separators", label)
	case strings.Contains(value, ".."):
		return fmt.Errorf("%s must not contain traversal", label)
	case value == string(os.PathSeparator):
		return fmt.Errorf("%s must not be empty path", label)
	default:
		return nil
	}
}

package engineer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type TemplateManifest struct {
	Name               string   `json:"name"`
	Version            string   `json:"version"`
	Entrypoint         string   `json:"entrypoint"`
	RequirementsFile   string   `json:"requirements_file"`
	DefaultTimeout     string   `json:"default_timeout"`
	DefaultBudgetCents int64    `json:"default_budget_cents"`
	ExpectedMetrics    []string `json:"expected_metrics"`
	ExpectedArtifacts  []string `json:"expected_artifacts"`
	SupportsLocal      bool     `json:"supports_local"`
	SupportsModal      bool     `json:"supports_modal"`
}

func loadTemplateManifest(templateName string) (TemplateManifest, string, error) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		return TemplateManifest{}, "", fmt.Errorf("resolve template root: runtime caller unavailable")
	}

	templateRoot := filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", "experiments", "templates", templateName))
	manifestPath := filepath.Join(templateRoot, "manifest.json")
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		return TemplateManifest{}, "", fmt.Errorf("read template manifest: %w", err)
	}

	var manifest TemplateManifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return TemplateManifest{}, "", fmt.Errorf("decode template manifest: %w", err)
	}
	if strings.TrimSpace(manifest.Name) == "" {
		manifest.Name = templateName
	}
	if strings.TrimSpace(manifest.Entrypoint) == "" {
		return TemplateManifest{}, "", fmt.Errorf("template %q missing entrypoint", templateName)
	}
	if strings.TrimSpace(manifest.RequirementsFile) == "" {
		manifest.RequirementsFile = "requirements.txt"
	}
	if manifest.DefaultBudgetCents <= 0 {
		manifest.DefaultBudgetCents = 2500
	}

	return manifest, templateRoot, nil
}

func (m TemplateManifest) timeout() time.Duration {
	if strings.TrimSpace(m.DefaultTimeout) == "" {
		return 45 * time.Minute
	}
	timeout, err := time.ParseDuration(m.DefaultTimeout)
	if err != nil {
		return 45 * time.Minute
	}
	return timeout
}

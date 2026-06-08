package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"
)

type ScaffolderConfig struct {
	ResearchRoot string
	GitBinary    string
	UVBinary     string
	GitUserName  string
	GitUserEmail string
}

type Scaffolder struct {
	logger *slog.Logger
	cfg    ScaffolderConfig
}

type MaterializeRequest struct {
	ProposalID             string
	ThreadID               string
	ExperimentID           string
	AgentsFile             []byte
	OpenCodeConfig         []byte
	ScratchpadFile         []byte
	RequirementsFile       []byte
	InitialContextManifest []byte
	InitialCommitMessage   string
}

type MaterializedWorkspace struct {
	Layout           Layout
	GitRoot          string
	InitialCommitSHA string
}

func NewScaffolder(logger *slog.Logger, cfg ScaffolderConfig) *Scaffolder {
	if logger == nil {
		logger = slog.Default()
	}
	if strings.TrimSpace(cfg.GitBinary) == "" {
		cfg.GitBinary = "git"
	}
	if strings.TrimSpace(cfg.UVBinary) == "" {
		cfg.UVBinary = "uv"
	}
	if strings.TrimSpace(cfg.GitUserName) == "" {
		cfg.GitUserName = "AutoLab Engineer"
	}
	if strings.TrimSpace(cfg.GitUserEmail) == "" {
		cfg.GitUserEmail = "engineer@autolab.local"
	}
	return &Scaffolder{logger: logger, cfg: cfg}
}

func (s *Scaffolder) Materialize(ctx context.Context, req MaterializeRequest) (MaterializedWorkspace, error) {
	layout, err := LayoutForExperiment(s.cfg.ResearchRoot, req.ThreadID, req.ExperimentID)
	if err != nil {
		return MaterializedWorkspace{}, err
	}
	if len(req.AgentsFile) == 0 {
		return MaterializedWorkspace{}, fmt.Errorf("agents file contents are required")
	}
	if len(req.OpenCodeConfig) == 0 {
		return MaterializedWorkspace{}, fmt.Errorf("opencode config contents are required")
	}

	for _, dir := range []string{layout.Root, layout.Outputs, layout.Logs, layout.Context} {
		if err := ctx.Err(); err != nil {
			return MaterializedWorkspace{}, err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return MaterializedWorkspace{}, fmt.Errorf("create workspace directory %q: %w", dir, err)
		}
	}

	scratchpad := req.ScratchpadFile
	if len(scratchpad) == 0 {
		scratchpad = defaultScratchpad()
	}
	contextManifest := req.InitialContextManifest
	if len(contextManifest) == 0 {
		contextManifest, err = defaultContextManifestJSON(layout, req.ThreadID, req.ExperimentID)
		if err != nil {
			return MaterializedWorkspace{}, fmt.Errorf("build default context manifest: %w", err)
		}
	}

	writes := map[string][]byte{
		layout.AgentsFile:          req.AgentsFile,
		layout.OpenCodeFile:        req.OpenCodeConfig,
		layout.Scratchpad:          scratchpad,
		layout.ContextManifestFile: contextManifest,
	}
	if len(req.RequirementsFile) > 0 {
		writes[layout.RequirementsFile] = req.RequirementsFile
	}
	for path, body := range writes {
		if err := os.WriteFile(path, body, 0o644); err != nil {
			return MaterializedWorkspace{}, fmt.Errorf("write %q: %w", path, err)
		}
	}

	if err := s.gitInit(ctx, layout.Root); err != nil {
		return MaterializedWorkspace{}, err
	}
	commitMessage := strings.TrimSpace(req.InitialCommitMessage)
	if commitMessage == "" {
		commitMessage = "initial workspace"
	}
	initialSHA, err := s.CommitAndTag(ctx, layout.Root, commitMessage, "")
	if err != nil {
		return MaterializedWorkspace{}, err
	}

	return MaterializedWorkspace{
		Layout:           layout,
		GitRoot:          layout.GitRoot,
		InitialCommitSHA: initialSHA,
	}, nil
}

func (s *Scaffolder) HeadSHA(ctx context.Context, dir string) (string, error) {
	out, err := s.gitOutput(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (s *Scaffolder) HasChanges(ctx context.Context, dir string) (bool, error) {
	out, err := s.gitOutput(ctx, dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

func (s *Scaffolder) Tag(ctx context.Context, dir, tag string) (string, error) {
	if strings.TrimSpace(tag) != "" {
		if _, err := s.gitOutput(ctx, dir, "tag", "-f", strings.TrimSpace(tag)); err != nil {
			return "", err
		}
	}
	return s.HeadSHA(ctx, dir)
}

func (s *Scaffolder) CommitAndTag(ctx context.Context, dir, msg, tag string) (string, error) {
	if _, err := s.gitOutput(ctx, dir, "add", "-A"); err != nil {
		return "", err
	}
	if _, err := s.gitOutput(ctx, dir, "commit", "-q", "--allow-empty", "-m", strings.TrimSpace(msg)); err != nil {
		return "", err
	}
	return s.Tag(ctx, dir, tag)
}

func (s *Scaffolder) gitInit(ctx context.Context, dir string) error {
	commands := [][]string{
		{"init", "-q"},
		{"checkout", "-q", "-B", "main"},
		{"config", "user.name", s.cfg.GitUserName},
		{"config", "user.email", s.cfg.GitUserEmail},
	}
	for _, args := range commands {
		if _, err := s.gitOutput(ctx, dir, args...); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scaffolder) gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, s.cfg.GitBinary, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %v: %w: %s", args, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

type defaultContextManifest struct {
	GeneratedAt   time.Time `json:"generated_at"`
	ThreadID      string    `json:"thread_id"`
	ExperimentID  string    `json:"experiment_id"`
	WorkspaceRoot string    `json:"workspace_root"`
	Files         []string  `json:"files"`
	ReferenceRepo struct {
		Status string `json:"status"`
	} `json:"reference_repo"`
}

func defaultContextManifestJSON(layout Layout, threadID, experimentID string) ([]byte, error) {
	payload := defaultContextManifest{
		GeneratedAt:   time.Now().UTC(),
		ThreadID:      threadID,
		ExperimentID:  experimentID,
		WorkspaceRoot: layout.Root,
		Files:         []string{},
	}
	payload.ReferenceRepo.Status = "not_requested"
	return json.MarshalIndent(payload, "", "  ")
}

func defaultScratchpad() []byte {
	return []byte("# Scratchpad\n\nUse this file for short iteration summaries. It is advisory memory, not the durable control-plane handoff.\n")
}

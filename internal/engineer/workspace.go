package engineer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/storage"
)

type WorkspaceManifest struct {
	RunID              string            `json:"run_id"`
	ExperimentID       string            `json:"experiment_id"`
	ProposalID         string            `json:"proposal_id"`
	ThreadID           string            `json:"thread_id"`
	TemplateName       string            `json:"template_name"`
	TemplateVersion    string            `json:"template_version"`
	CreatedAt          time.Time         `json:"created_at"`
	Command            []string          `json:"command"`
	Environment        map[string]string `json:"environment"`
	OriginalRunSpec    RunSpec           `json:"original_run_spec"`
	ResolvedRunSpec    RunSpec           `json:"resolved_run_spec"`
	ValidationWarnings []string          `json:"validation_warnings"`
	SourceTemplatePath string            `json:"source_template_path"`
	SourceTemplateHash map[string]string `json:"source_template_hash"`
}

type MaterializedWorkspace struct {
	Path              string
	URI               string
	ManifestPath      string
	ManifestJSON      []byte
	RunConfigJSON     json.RawMessage
	WorkspaceManifest WorkspaceManifest
	TemplateManifest  TemplateManifest
	Command           []string
	Environment       map[string]string
	CodeRef           string
	EnvironmentRef    string
	DatasetRefsJSON   json.RawMessage
	ResolvedRunSpec   RunSpec
}

func materializeWorkspace(
	ctx context.Context,
	config ServiceConfig,
	experiment research.Experiment,
	run research.ExperimentRun,
	candidate research.EngineerDispatchCandidate,
	validation RunSpecValidationResult,
	specMap map[string]any,
) (MaterializedWorkspace, error) {
	manifest, templateRoot, err := loadTemplateManifest(validation.Resolved.TemplateName)
	if err != nil {
		return MaterializedWorkspace{}, err
	}

	absoluteWorkspaceRoot, err := filepath.Abs(config.WorkspacesDir)
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("resolve workspaces dir: %w", err)
	}

	workspacePath := filepath.Join(absoluteWorkspaceRoot, experiment.ID, run.ID)
	for _, dir := range []string{
		workspacePath,
		filepath.Join(workspacePath, "template"),
		filepath.Join(workspacePath, "inputs"),
		filepath.Join(workspacePath, "outputs"),
		filepath.Join(workspacePath, "logs"),
		filepath.Join(workspacePath, "patches"),
	} {
		if err := ctx.Err(); err != nil {
			return MaterializedWorkspace{}, err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return MaterializedWorkspace{}, fmt.Errorf("create workspace dir: %w", err)
		}
	}

	if err := copyDir(templateRoot, filepath.Join(workspacePath, "template")); err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("copy template into workspace: %w", err)
	}

	inputSpecJSON, err := json.MarshalIndent(specMap, "", "  ")
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("marshal workspace input spec: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workspacePath, "inputs", "spec.json"), inputSpecJSON, 0o644); err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("write workspace input spec: %w", err)
	}

	command := append([]string(nil), validation.Resolved.Command...)
	if len(command) == 0 {
		command = []string{"python", filepath.ToSlash(filepath.Join("template", manifest.Entrypoint))}
	}
	environment := map[string]string{
		"AUTOLAB_RUN_ID":         run.ID,
		"AUTOLAB_EXPERIMENT_ID":  experiment.ID,
		"AUTOLAB_PROPOSAL_ID":    candidate.ProposalID,
		"AUTOLAB_THREAD_ID":      candidate.ThreadID,
		"AUTOLAB_PROVIDER":       validation.Resolved.ExecutionMode,
		"AUTOLAB_NETWORK_POLICY": validation.Resolved.NetworkPolicy,
	}
	for key, value := range validation.Resolved.EntrypointEnv {
		environment[key] = value
	}

	sourceHashes, err := hashDir(templateRoot)
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("hash source template: %w", err)
	}

	workspaceManifest := WorkspaceManifest{
		RunID:              run.ID,
		ExperimentID:       experiment.ID,
		ProposalID:         candidate.ProposalID,
		ThreadID:           candidate.ThreadID,
		TemplateName:       manifest.Name,
		TemplateVersion:    manifest.Version,
		CreatedAt:          time.Now().UTC(),
		Command:            command,
		Environment:        environment,
		OriginalRunSpec:    validation.Original,
		ResolvedRunSpec:    validation.Resolved,
		ValidationWarnings: append([]string(nil), validation.Warnings...),
		SourceTemplatePath: templateRoot,
		SourceTemplateHash: sourceHashes,
	}

	workspaceManifestJSON, err := json.MarshalIndent(workspaceManifest, "", "  ")
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("marshal workspace manifest: %w", err)
	}
	manifestPath := filepath.Join(workspacePath, "manifest.json")
	if err := os.WriteFile(manifestPath, workspaceManifestJSON, 0o644); err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("write workspace manifest: %w", err)
	}

	runConfigJSON, err := json.Marshal(map[string]any{
		"provider_name":    validation.Resolved.ExecutionMode,
		"template_name":    manifest.Name,
		"template_version": manifest.Version,
		"command":          command,
		"timeout":          validation.Resolved.Timeout,
		"budget_cents":     validation.Resolved.BudgetCents,
		"workspace_uri":    storage.FileURIFromPath(workspacePath),
		"run_spec": map[string]any{
			"original": validation.Original,
			"resolved": validation.Resolved,
			"warnings": validation.Warnings,
		},
	})
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("marshal run config: %w", err)
	}

	datasetRefsJSON, err := json.Marshal([]string{"seed-paper-datasets"})
	if err != nil {
		return MaterializedWorkspace{}, fmt.Errorf("marshal dataset refs: %w", err)
	}

	return MaterializedWorkspace{
		Path:              workspacePath,
		URI:               storage.FileURIFromPath(workspacePath),
		ManifestPath:      manifestPath,
		ManifestJSON:      workspaceManifestJSON,
		RunConfigJSON:     runConfigJSON,
		WorkspaceManifest: workspaceManifest,
		TemplateManifest:  manifest,
		Command:           command,
		Environment:       environment,
		CodeRef:           templateRoot,
		EnvironmentRef:    validation.Resolved.ExecutionMode,
		DatasetRefsJSON:   datasetRefsJSON,
		ResolvedRunSpec:   validation.Resolved,
	}, nil
}

func loadWorkspaceManifest(path string) (WorkspaceManifest, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return WorkspaceManifest{}, fmt.Errorf("read workspace manifest: %w", err)
	}

	var manifest WorkspaceManifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return WorkspaceManifest{}, fmt.Errorf("decode workspace manifest: %w", err)
	}
	return manifest, nil
}

func createPatchBundle(templateRoot, workspaceTemplatePath string) ([]byte, bool, error) {
	sourceHashes, err := hashDir(templateRoot)
	if err != nil {
		return nil, false, err
	}
	workspaceHashes, err := hashDir(workspaceTemplatePath)
	if err != nil {
		return nil, false, err
	}

	seen := make(map[string]struct{})
	changes := make([]map[string]any, 0)
	for path, sourceHash := range sourceHashes {
		seen[path] = struct{}{}
		workspaceHash, ok := workspaceHashes[path]
		if ok && workspaceHash == sourceHash {
			continue
		}

		change := map[string]any{
			"path":           path,
			"source_hash":    sourceHash,
			"workspace_hash": workspaceHash,
		}
		change["source_content"] = strings.TrimSpace(string(readPatchFile(filepath.Join(templateRoot, path))))
		change["workspace_content"] = strings.TrimSpace(string(readPatchFile(filepath.Join(workspaceTemplatePath, path))))
		if !ok {
			change["change_type"] = "deleted"
		} else {
			change["change_type"] = "modified"
		}
		changes = append(changes, change)
	}

	for path, workspaceHash := range workspaceHashes {
		if _, ok := seen[path]; ok {
			continue
		}
		changes = append(changes, map[string]any{
			"path":              path,
			"change_type":       "added",
			"source_hash":       "",
			"workspace_hash":    workspaceHash,
			"source_content":    "",
			"workspace_content": strings.TrimSpace(string(readPatchFile(filepath.Join(workspaceTemplatePath, path)))),
		})
	}

	if len(changes) == 0 {
		return nil, false, nil
	}

	sort.Slice(changes, func(i, j int) bool {
		return fmt.Sprint(changes[i]["path"]) < fmt.Sprint(changes[j]["path"])
	})

	patchJSON, err := json.MarshalIndent(map[string]any{
		"changed_at": time.Now().UTC(),
		"changes":    changes,
	}, "", "  ")
	if err != nil {
		return nil, false, fmt.Errorf("marshal patch bundle: %w", err)
	}

	return patchJSON, true, nil
}

func copyDir(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}

		targetPath := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}

		sourceFile, err := os.Open(path)
		if err != nil {
			return err
		}
		defer sourceFile.Close()

		info, err := entry.Info()
		if err != nil {
			return err
		}

		targetFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer targetFile.Close()

		_, err = io.Copy(targetFile, sourceFile)
		return err
	})
}

func hashDir(root string) (map[string]string, error) {
	hashes := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		hashes[filepath.ToSlash(relative)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return hashes, nil
}

func readPatchFile(path string) []byte {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if len(content) > 32*1024 {
		return content[:32*1024]
	}
	return content
}

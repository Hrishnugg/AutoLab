package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type LocalPythonProvider struct {
	pythonBin      string
	defaultTimeout time.Duration

	mu   sync.Mutex
	runs map[string]*localPythonRun
}

type localPythonRun struct {
	spec            MaterializedRunSpec
	providerRunID   string
	cmd             *exec.Cmd
	status          string
	startedAt       *time.Time
	finishedAt      *time.Time
	costCents       int64
	cancelRequested bool
	failureSummary  string
	waitErr         error
}

func NewLocalPythonProvider(pythonBin string, defaultTimeout time.Duration) *LocalPythonProvider {
	if strings.TrimSpace(pythonBin) == "" {
		pythonBin = "python3"
	}
	if defaultTimeout <= 0 {
		defaultTimeout = 45 * time.Minute
	}

	return &LocalPythonProvider{
		pythonBin:      pythonBin,
		defaultTimeout: defaultTimeout,
		runs:           make(map[string]*localPythonRun),
	}
}

func (p *LocalPythonProvider) Name() string {
	return "local_python"
}

func (p *LocalPythonProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsLocalWorkspaces: true,
	}
}

func (p *LocalPythonProvider) LaunchRun(ctx context.Context, spec MaterializedRunSpec) (ProviderRun, error) {
	if strings.TrimSpace(spec.RunID) == "" {
		return ProviderRun{}, fmt.Errorf("missing run id")
	}
	if strings.TrimSpace(spec.WorkspacePath) == "" {
		return ProviderRun{}, fmt.Errorf("missing workspace path")
	}
	if len(spec.Command) == 0 {
		return ProviderRun{}, fmt.Errorf("missing run command")
	}

	providerRunID := "local-" + spec.RunID

	if err := p.prepareWorkspace(ctx, spec.WorkspacePath); err != nil {
		return ProviderRun{}, err
	}
	if err := p.ensureVirtualenv(ctx, spec.WorkspacePath); err != nil {
		return ProviderRun{}, err
	}
	if err := p.installRequirements(ctx, spec.WorkspacePath); err != nil {
		return ProviderRun{}, err
	}

	stdoutPath := filepath.Join(spec.WorkspacePath, "logs", "stdout.log")
	stderrPath := filepath.Join(spec.WorkspacePath, "logs", "stderr.log")
	stdoutFile, err := os.OpenFile(stdoutPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return ProviderRun{}, &PreflightError{Message: "open stdout log", Err: err}
	}
	defer stdoutFile.Close()

	stderrFile, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return ProviderRun{}, &PreflightError{Message: "open stderr log", Err: err}
	}
	defer stderrFile.Close()

	command := append([]string(nil), spec.Command...)
	command[0] = p.resolveCommandBinary(spec.WorkspacePath, command[0])

	runCtx := context.Background()
	if spec.Timeout <= 0 {
		spec.Timeout = p.defaultTimeout
	}
	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(context.Background(), spec.Timeout)
		defer func() {
			if err != nil {
				cancel()
			}
		}()
		_ = cancel
	}

	cmd := exec.CommandContext(runCtx, command[0], command[1:]...)
	cmd.Dir = spec.WorkspacePath
	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrFile
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	for key, value := range spec.Environment {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", key, value))
	}

	if err := cmd.Start(); err != nil {
		return ProviderRun{}, &PreflightError{Message: "start local python run", Err: err}
	}

	startedAt := time.Now().UTC()
	run := &localPythonRun{
		spec:          spec,
		providerRunID: providerRunID,
		cmd:           cmd,
		status:        "running",
		startedAt:     &startedAt,
		costCents:     estimateLocalCostCents(spec),
	}

	p.mu.Lock()
	p.runs[providerRunID] = run
	p.mu.Unlock()

	go p.waitForCompletion(runCtx, run, stdoutPath, stderrPath)

	return ProviderRun{
		ProviderRunID: providerRunID,
		Status:        "running",
		Metadata: map[string]any{
			"provider":       p.Name(),
			"workspace_path": spec.WorkspacePath,
			"command":        command,
		},
	}, nil
}

func (p *LocalPythonProvider) GetRun(_ context.Context, providerRunID string) (ProviderRunStatus, error) {
	run := p.getRun(providerRunID)
	if run == nil {
		return ProviderRunStatus{}, fmt.Errorf("local python run %q not found", providerRunID)
	}

	metrics := readJSONFile(filepath.Join(run.spec.WorkspacePath, "outputs", "metrics.json"))
	summaryPayload := readJSONFile(filepath.Join(run.spec.WorkspacePath, "outputs", "run_summary.json"))
	artifactsPayload := readJSONFile(filepath.Join(run.spec.WorkspacePath, "outputs", "artifacts_manifest.json"))

	summaryText := strings.TrimSpace(string(readOptionalFile(filepath.Join(run.spec.WorkspacePath, "logs", "stderr.log"))))
	if value, ok := summaryPayload["summary"].(string); ok && strings.TrimSpace(value) != "" {
		summaryText = value
	}

	if run.status == "running" {
		summaryText = "Local Python run is still executing."
	}

	logPayload := map[string]any{
		"provider":            p.Name(),
		"workspace_path":      run.spec.WorkspacePath,
		"artifacts_manifest":  artifactsPayload,
		"stdout_path":         filepath.Join(run.spec.WorkspacePath, "logs", "stdout.log"),
		"stderr_path":         filepath.Join(run.spec.WorkspacePath, "logs", "stderr.log"),
		"timeout_seconds":     int(run.spec.Timeout.Seconds()),
		"budget_cents":        run.spec.BudgetCents,
		"cancel_requested":    run.cancelRequested,
		"failure_summary":     run.failureSummary,
		"completed_with_wait": run.waitErr == nil,
	}

	return ProviderRunStatus{
		ProviderRunID:  providerRunID,
		Status:         run.status,
		Metrics:        metrics,
		CostCents:      run.costCents,
		StartedAt:      run.startedAt,
		FinishedAt:     run.finishedAt,
		LogPayload:     logPayload,
		Summary:        summaryText,
		FailureSummary: run.failureSummary,
		ProviderMetadata: map[string]any{
			"provider":       p.Name(),
			"workspace_path": run.spec.WorkspacePath,
		},
	}, nil
}

func (p *LocalPythonProvider) CancelRun(_ context.Context, providerRunID string) error {
	run := p.getRun(providerRunID)
	if run == nil {
		return fmt.Errorf("local python run %q not found", providerRunID)
	}
	if run.cmd == nil || run.cmd.Process == nil || run.status != "running" {
		return nil
	}

	p.mu.Lock()
	run.cancelRequested = true
	p.mu.Unlock()

	if err := run.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return fmt.Errorf("cancel local python run: %w", err)
	}

	return nil
}

func (p *LocalPythonProvider) PauseRun(_ context.Context, _ string) error {
	return ErrPauseUnsupported
}

func (p *LocalPythonProvider) prepareWorkspace(ctx context.Context, workspacePath string) error {
	paths := []string{
		workspacePath,
		filepath.Join(workspacePath, "logs"),
		filepath.Join(workspacePath, "outputs"),
		filepath.Join(workspacePath, "patches"),
	}
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			return &PreflightError{Message: "prepare workspace", Err: err}
		}
	}
	return nil
}

func (p *LocalPythonProvider) ensureVirtualenv(ctx context.Context, workspacePath string) error {
	venvPython := filepath.Join(workspacePath, ".venv", "bin", "python")
	if _, err := os.Stat(venvPython); err == nil {
		return nil
	}

	cmd := exec.CommandContext(ctx, p.pythonBin, "-m", "venv", filepath.Join(workspacePath, ".venv"))
	cmd.Dir = workspacePath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return &PreflightError{
			Message: fmt.Sprintf("create virtualenv (%s)", strings.TrimSpace(string(output))),
			Err:     err,
		}
	}
	return nil
}

func (p *LocalPythonProvider) installRequirements(ctx context.Context, workspacePath string) error {
	requirementsPath := filepath.Join(workspacePath, "template", "requirements.txt")
	content, err := os.ReadFile(requirementsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return &PreflightError{Message: "read requirements file", Err: err}
	}
	if strings.TrimSpace(string(content)) == "" {
		return nil
	}

	venvPython := filepath.Join(workspacePath, ".venv", "bin", "python")
	cmd := exec.CommandContext(ctx, venvPython, "-m", "pip", "install", "-r", requirementsPath)
	cmd.Dir = workspacePath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return &PreflightError{
			Message: fmt.Sprintf("install requirements (%s)", strings.TrimSpace(string(output))),
			Err:     err,
		}
	}
	return nil
}

func (p *LocalPythonProvider) resolveCommandBinary(workspacePath, binary string) string {
	if binary != "python" && binary != "python3" {
		return binary
	}
	return filepath.Join(workspacePath, ".venv", "bin", "python")
}

func (p *LocalPythonProvider) waitForCompletion(ctx context.Context, run *localPythonRun, stdoutPath, stderrPath string) {
	err := run.cmd.Wait()
	finishedAt := time.Now().UTC()

	p.mu.Lock()
	defer p.mu.Unlock()

	run.finishedAt = &finishedAt
	run.waitErr = err

	switch {
	case run.cancelRequested:
		run.status = "cancelled"
		run.failureSummary = "Run cancelled by operator."
	case errorsFromTimeout(ctx):
		run.status = "timed_out"
		run.failureSummary = "Run exceeded the configured timeout."
	case err != nil:
		run.status = "failed"
		run.failureSummary = buildFailureSummary(stderrPath, err)
	default:
		run.status = inferLocalSuccessStatus(run.spec.WorkspacePath)
		if run.status != "succeeded" {
			run.failureSummary = "Run completed without producing required output bundle."
		}
	}
}

func (p *LocalPythonProvider) getRun(providerRunID string) *localPythonRun {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.runs[providerRunID]
}

func buildFailureSummary(stderrPath string, waitErr error) string {
	stderr := strings.TrimSpace(string(readOptionalFile(stderrPath)))
	if stderr == "" {
		return waitErr.Error()
	}
	lines := strings.Split(stderr, "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	return strings.Join(lines, "\n")
}

func inferLocalSuccessStatus(workspacePath string) string {
	required := []string{
		filepath.Join(workspacePath, "outputs", "run_summary.json"),
		filepath.Join(workspacePath, "outputs", "metrics.json"),
		filepath.Join(workspacePath, "outputs", "artifacts_manifest.json"),
		filepath.Join(workspacePath, "logs", "stdout.log"),
		filepath.Join(workspacePath, "logs", "stderr.log"),
	}
	for _, path := range required {
		if _, err := os.Stat(path); err != nil {
			return "failed"
		}
	}
	return "succeeded"
}

func estimateLocalCostCents(spec MaterializedRunSpec) int64 {
	if spec.BudgetCents <= 0 {
		return 0
	}
	cost := spec.BudgetCents / 5
	if cost <= 0 {
		cost = 100
	}
	return cost
}

func errorsFromTimeout(ctx context.Context) bool {
	return ctx != nil && ctx.Err() != nil && ctx.Err() == context.DeadlineExceeded
}

func readOptionalFile(path string) []byte {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return content
}

func readJSONFile(path string) map[string]any {
	content := readOptionalFile(path)
	if len(content) == 0 {
		return map[string]any{}
	}
	var payload map[string]any
	if err := json.Unmarshal(content, &payload); err != nil {
		return map[string]any{
			"raw": string(content),
		}
	}
	return payload
}

package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	modal "github.com/modal-labs/libmodal/modal-go"
)

type ModalConfig struct {
	TokenID     string
	TokenSecret string
	Environment string
	AppName     string
	BaseImage   string
	CPU         float64
	MemoryMiB   int
}

type ModalClient interface {
	LaunchRun(context.Context, ModalLaunchRequest) (ModalLaunchResponse, error)
	GetRun(context.Context, string) (ModalRunResponse, error)
	CancelRun(context.Context, string) error
}

type ModalLaunchRequest struct {
	RunID           string            `json:"run_id"`
	ExperimentID    string            `json:"experiment_id"`
	ProposalID      string            `json:"proposal_id"`
	ThreadID        string            `json:"thread_id"`
	TemplateName    string            `json:"template_name"`
	WorkspacePath   string            `json:"workspace_path"`
	BaseImage       string            `json:"base_image"`
	Command         []string          `json:"command"`
	Environment     map[string]string `json:"environment"`
	CPU             float64           `json:"cpu"`
	MemoryMiB       int               `json:"memory_mib"`
	GPU             string            `json:"gpu"`
	TimeoutSec      int               `json:"timeout_sec"`
	BudgetCents     int64             `json:"budget_cents"`
	NetworkPolicy   string            `json:"network_policy"`
	SecretRefs      []string          `json:"secret_refs"`
	ExpectedOutputs []string          `json:"expected_outputs"`
	Spec            map[string]any    `json:"spec"`
}

type ModalLaunchResponse struct {
	ProviderRunID string         `json:"provider_run_id"`
	Status        string         `json:"status"`
	Metadata      map[string]any `json:"metadata"`
}

type ModalRunResponse struct {
	ProviderRunID    string         `json:"provider_run_id"`
	Status           string         `json:"status"`
	Metrics          map[string]any `json:"metrics"`
	CostCents        int64          `json:"cost_cents"`
	StartedAt        *time.Time     `json:"started_at"`
	FinishedAt       *time.Time     `json:"finished_at"`
	Summary          string         `json:"summary"`
	FailureSummary   string         `json:"failure_summary"`
	LogPayload       map[string]any `json:"log_payload"`
	ProviderMetadata map[string]any `json:"provider_metadata"`
}

type ModalProvider struct {
	client ModalClient
}

func NewModalProvider(cfg ModalConfig) *ModalProvider {
	return &ModalProvider{
		client: newSDKModalClient(cfg),
	}
}

func NewModalProviderWithClient(client ModalClient) *ModalProvider {
	return &ModalProvider{client: client}
}

func (p *ModalProvider) Name() string {
	return "modal"
}

func (p *ModalProvider) Capabilities() ProviderCapabilities {
	return ProviderCapabilities{
		SupportsRemoteExecution: true,
	}
}

func (p *ModalProvider) LaunchRun(ctx context.Context, spec MaterializedRunSpec) (ProviderRun, error) {
	if p.client == nil {
		return ProviderRun{}, fmt.Errorf("modal provider not configured")
	}

	response, err := p.client.LaunchRun(ctx, ModalLaunchRequest{
		RunID:           spec.RunID,
		ExperimentID:    spec.ExperimentID,
		ProposalID:      spec.ProposalID,
		ThreadID:        spec.ThreadID,
		TemplateName:    spec.TemplateName,
		WorkspacePath:   spec.WorkspacePath,
		BaseImage:       spec.BaseImage,
		Command:         append([]string(nil), spec.Command...),
		Environment:     cloneStringMap(spec.Environment),
		CPU:             spec.CPU,
		MemoryMiB:       spec.MemoryMiB,
		GPU:             modalGPUType(spec.GPU),
		TimeoutSec:      int(spec.Timeout.Seconds()),
		BudgetCents:     spec.BudgetCents,
		NetworkPolicy:   spec.NetworkPolicy,
		SecretRefs:      append([]string(nil), spec.SecretRefs...),
		ExpectedOutputs: append([]string(nil), spec.ExpectedOutputs...),
		Spec:            spec.Spec,
	})
	if err != nil {
		return ProviderRun{}, err
	}

	return ProviderRun{
		ProviderRunID: response.ProviderRunID,
		Status:        response.Status,
		Metadata:      response.Metadata,
	}, nil
}

func modalGPUType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "cpu":
		return ""
	case "t4_or_equivalent":
		return "T4"
	case "l40s_or_equivalent":
		return "L40S"
	case "a100_or_equivalent":
		return "A100"
	default:
		return strings.TrimSpace(value)
	}
}

func (p *ModalProvider) GetRun(ctx context.Context, providerRunID string) (ProviderRunStatus, error) {
	if p.client == nil {
		return ProviderRunStatus{}, fmt.Errorf("modal provider not configured")
	}

	response, err := p.client.GetRun(ctx, providerRunID)
	if err != nil {
		return ProviderRunStatus{}, err
	}

	return ProviderRunStatus{
		ProviderRunID:    response.ProviderRunID,
		Status:           response.Status,
		Metrics:          response.Metrics,
		CostCents:        response.CostCents,
		StartedAt:        response.StartedAt,
		FinishedAt:       response.FinishedAt,
		Summary:          response.Summary,
		FailureSummary:   response.FailureSummary,
		LogPayload:       response.LogPayload,
		ProviderMetadata: response.ProviderMetadata,
	}, nil
}

func (p *ModalProvider) CancelRun(ctx context.Context, providerRunID string) error {
	if p.client == nil {
		return fmt.Errorf("modal provider not configured")
	}
	return p.client.CancelRun(ctx, providerRunID)
}

func (p *ModalProvider) PauseRun(_ context.Context, _ string) error {
	return ErrPauseUnsupported
}

type sdkModalClient struct {
	cfg ModalConfig

	once   sync.Once
	client *modal.Client
	err    error

	mu   sync.Mutex
	runs map[string]*modalRun
}

type modalRun struct {
	request         ModalLaunchRequest
	sandbox         *modal.Sandbox
	process         *modal.ContainerProcess
	status          string
	startedAt       *time.Time
	finishedAt      *time.Time
	cancelRequested bool
	failureSummary  string
	costCents       int64
}

func newSDKModalClient(cfg ModalConfig) ModalClient {
	if strings.TrimSpace(cfg.AppName) == "" {
		cfg.AppName = "autolab-engineer"
	}
	if strings.TrimSpace(cfg.BaseImage) == "" {
		cfg.BaseImage = "python:3.11-slim"
	}
	if cfg.CPU <= 0 {
		cfg.CPU = 2
	}
	if cfg.MemoryMiB <= 0 {
		cfg.MemoryMiB = 4096
	}

	return &sdkModalClient{
		cfg:  cfg,
		runs: make(map[string]*modalRun),
	}
}

func (c *sdkModalClient) LaunchRun(ctx context.Context, request ModalLaunchRequest) (ModalLaunchResponse, error) {
	if strings.TrimSpace(request.WorkspacePath) == "" {
		return ModalLaunchResponse{}, fmt.Errorf("missing workspace path")
	}
	if len(request.Command) == 0 {
		return ModalLaunchResponse{}, fmt.Errorf("missing run command")
	}

	client, err := c.ensureClient()
	if err != nil {
		return ModalLaunchResponse{}, err
	}

	app, err := client.Apps.FromName(ctx, c.cfg.AppName, &modal.AppFromNameParams{
		Environment:     strings.TrimSpace(c.cfg.Environment),
		CreateIfMissing: true,
	})
	if err != nil {
		return ModalLaunchResponse{}, fmt.Errorf("lookup modal app: %w", err)
	}

	image := client.Images.FromRegistry(defaultString(request.BaseImage, c.cfg.BaseImage), nil)
	secrets, err := c.resolveSecrets(ctx, client, request.SecretRefs)
	if err != nil {
		return ModalLaunchResponse{}, &PreflightError{Message: "resolve modal secrets", Err: err}
	}
	sandbox, err := client.Sandboxes.Create(ctx, app, image, &modal.SandboxCreateParams{
		CPU:          defaultFloat(request.CPU, c.cfg.CPU),
		MemoryMiB:    defaultInt(request.MemoryMiB, c.cfg.MemoryMiB),
		GPU:          strings.TrimSpace(request.GPU),
		Timeout:      durationOrDefault(request.TimeoutSec),
		Workdir:      "/workspace",
		BlockNetwork: strings.EqualFold(strings.TrimSpace(request.NetworkPolicy), "restricted"),
		Secrets:      secrets,
	})
	if err != nil {
		return ModalLaunchResponse{}, fmt.Errorf("create modal sandbox: %w", err)
	}

	if err := c.uploadWorkspace(ctx, sandbox, request.WorkspacePath); err != nil {
		return ModalLaunchResponse{}, &PreflightError{Message: "upload workspace to modal sandbox", Err: err}
	}
	if err := c.preparePython(ctx, sandbox); err != nil {
		return ModalLaunchResponse{}, &PreflightError{Message: "prepare modal sandbox python environment", Err: err}
	}

	process, err := sandbox.Exec(ctx, replacePythonBinary(request.Command), &modal.SandboxExecParams{
		Stdout:  modal.Pipe,
		Stderr:  modal.Pipe,
		Workdir: "/workspace",
		Timeout: durationOrDefault(request.TimeoutSec),
		Env:     cloneStringMap(request.Environment),
	})
	if err != nil {
		return ModalLaunchResponse{}, fmt.Errorf("exec modal sandbox command: %w", err)
	}

	now := time.Now().UTC()
	run := &modalRun{
		request:   request,
		sandbox:   sandbox,
		process:   process,
		status:    "running",
		startedAt: &now,
		costCents: estimateModalCostCents(request.BudgetCents),
	}

	c.mu.Lock()
	c.runs[sandbox.SandboxID] = run
	c.mu.Unlock()

	go c.copyProcessStream(process.Stdout, filepath.Join(request.WorkspacePath, "logs", "stdout.log"))
	go c.copyProcessStream(process.Stderr, filepath.Join(request.WorkspacePath, "logs", "stderr.log"))
	go c.waitForCompletion(run)

	return ModalLaunchResponse{
		ProviderRunID: sandbox.SandboxID,
		Status:        "running",
		Metadata: map[string]any{
			"provider":       "modal",
			"app_name":       c.cfg.AppName,
			"environment":    c.cfg.Environment,
			"sandbox_id":     sandbox.SandboxID,
			"base_image":     defaultString(request.BaseImage, c.cfg.BaseImage),
			"workspace_path": request.WorkspacePath,
			"network_policy": request.NetworkPolicy,
		},
	}, nil
}

func (c *sdkModalClient) GetRun(_ context.Context, providerRunID string) (ModalRunResponse, error) {
	c.mu.Lock()
	run := c.runs[providerRunID]
	c.mu.Unlock()
	if run == nil {
		return ModalRunResponse{}, fmt.Errorf("modal sandbox %q not found: %w", providerRunID, ErrProviderRunNotFound)
	}

	metrics := readJSONMap(filepath.Join(run.request.WorkspacePath, "outputs", "metrics.json"))
	summary := readSummary(filepath.Join(run.request.WorkspacePath, "outputs", "run_summary.json"), run.failureSummary, run.status)

	return ModalRunResponse{
		ProviderRunID:  providerRunID,
		Status:         run.status,
		Metrics:        metrics,
		CostCents:      run.costCents,
		StartedAt:      run.startedAt,
		FinishedAt:     run.finishedAt,
		Summary:        summary,
		FailureSummary: run.failureSummary,
		LogPayload: map[string]any{
			"provider":       "modal",
			"sandbox_id":     providerRunID,
			"workspace_path": run.request.WorkspacePath,
			"app_name":       c.cfg.AppName,
			"network_policy": run.request.NetworkPolicy,
		},
		ProviderMetadata: map[string]any{
			"provider":    "modal",
			"app_name":    c.cfg.AppName,
			"environment": c.cfg.Environment,
			"sandbox_id":  providerRunID,
			"base_image":  run.request.BaseImage,
		},
	}, nil
}

func (c *sdkModalClient) CancelRun(ctx context.Context, providerRunID string) error {
	c.mu.Lock()
	run := c.runs[providerRunID]
	if run != nil {
		run.cancelRequested = true
	}
	c.mu.Unlock()
	if run == nil {
		return fmt.Errorf("modal sandbox %q not found", providerRunID)
	}

	if _, err := run.sandbox.Terminate(ctx, nil); err != nil {
		return fmt.Errorf("terminate modal sandbox: %w", err)
	}
	return nil
}

func (c *sdkModalClient) ensureClient() (*modal.Client, error) {
	c.once.Do(func() {
		switch {
		case strings.TrimSpace(c.cfg.TokenID) != "" || strings.TrimSpace(c.cfg.TokenSecret) != "":
			c.client, c.err = modal.NewClientWithOptions(&modal.ClientParams{
				TokenID:     strings.TrimSpace(c.cfg.TokenID),
				TokenSecret: strings.TrimSpace(c.cfg.TokenSecret),
				Environment: strings.TrimSpace(c.cfg.Environment),
			})
		default:
			c.client, c.err = modal.NewClient()
		}
	})
	if c.err != nil {
		return nil, fmt.Errorf("create modal client: %w", c.err)
	}
	return c.client, nil
}

func (c *sdkModalClient) preparePython(ctx context.Context, sandbox *modal.Sandbox) error {
	if err := execAndExpectZero(ctx, sandbox, []string{"mkdir", "-p", "/workspace/logs", "/workspace/outputs", "/workspace/patches"}); err != nil {
		return err
	}
	if err := execAndExpectZero(ctx, sandbox, []string{"python", "-m", "venv", "/workspace/.venv"}); err != nil {
		return err
	}

	requirementsPath := "/workspace/template/requirements.txt"
	content, err := c.readRemoteFile(ctx, sandbox, requirementsPath)
	if err == nil && strings.TrimSpace(string(content)) != "" {
		if err := execAndExpectZero(ctx, sandbox, []string{"/workspace/.venv/bin/python", "-m", "pip", "install", "-r", requirementsPath}); err != nil {
			return err
		}
	}
	return nil
}

func (c *sdkModalClient) resolveSecrets(ctx context.Context, client *modal.Client, secretRefs []string) ([]*modal.Secret, error) {
	if len(secretRefs) == 0 {
		return nil, nil
	}

	out := make([]*modal.Secret, 0, len(secretRefs))
	for _, secretName := range secretRefs {
		secretName = strings.TrimSpace(secretName)
		if secretName == "" {
			continue
		}
		secret, err := client.Secrets.FromName(ctx, secretName, nil)
		if err != nil {
			return nil, fmt.Errorf("load secret %q: %w", secretName, err)
		}
		out = append(out, secret)
	}
	return out, nil
}

func (c *sdkModalClient) uploadWorkspace(ctx context.Context, sandbox *modal.Sandbox, workspacePath string) error {
	if err := filepath.Walk(workspacePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(workspacePath, path)
		if err != nil {
			return err
		}
		if relative == "." || strings.HasPrefix(relative, ".venv") {
			return nil
		}

		remotePath := filepath.ToSlash(filepath.Join("/workspace", relative))
		if info.IsDir() {
			return execAndExpectZero(ctx, sandbox, []string{"mkdir", "-p", remotePath})
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return c.writeRemoteFile(ctx, sandbox, remotePath, content)
	}); err != nil {
		return fmt.Errorf("walk local workspace: %w", err)
	}
	return nil
}

func (c *sdkModalClient) waitForCompletion(run *modalRun) {
	returnCode, err := run.process.Wait(context.Background())
	finishedAt := time.Now().UTC()

	c.mu.Lock()
	defer c.mu.Unlock()

	run.finishedAt = &finishedAt

	switch {
	case run.cancelRequested:
		run.status = "cancelled"
		run.failureSummary = "Run cancelled by operator."
	case err != nil:
		run.status = "failed"
		run.failureSummary = err.Error()
	default:
		if syncErr := c.syncOutputs(run); syncErr != nil {
			run.status = "failed"
			run.failureSummary = syncErr.Error()
		} else if returnCode == 0 && remoteBundleExists(run.request.WorkspacePath) {
			run.status = "succeeded"
		} else {
			run.status = "failed"
			run.failureSummary = fmt.Sprintf("modal process exited with code %d", returnCode)
		}
	}
}

func (c *sdkModalClient) syncOutputs(run *modalRun) error {
	paths := []string{
		"/workspace/outputs/run_summary.json",
		"/workspace/outputs/metrics.json",
		"/workspace/outputs/artifacts_manifest.json",
		"/workspace/outputs/eval_log.json",
	}
	for _, remotePath := range paths {
		content, err := c.readRemoteFile(context.Background(), run.sandbox, remotePath)
		if err != nil {
			continue
		}
		localPath := filepath.Join(run.request.WorkspacePath, strings.TrimPrefix(remotePath, "/workspace/"))
		if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(localPath, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (c *sdkModalClient) writeRemoteFile(ctx context.Context, sandbox *modal.Sandbox, remotePath string, data []byte) error {
	file, err := sandbox.Open(ctx, remotePath, "w")
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Flush()
}

func (c *sdkModalClient) readRemoteFile(ctx context.Context, sandbox *modal.Sandbox, remotePath string) ([]byte, error) {
	file, err := sandbox.Open(ctx, remotePath, "r")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func (c *sdkModalClient) copyProcessStream(stream io.ReadCloser, targetPath string) {
	defer stream.Close()
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return
	}
	file, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = io.Copy(file, stream)
}

func execAndExpectZero(ctx context.Context, sandbox *modal.Sandbox, command []string) error {
	process, err := sandbox.Exec(ctx, command, &modal.SandboxExecParams{
		Stdout:  modal.Pipe,
		Stderr:  modal.Pipe,
		Workdir: "/workspace",
	})
	if err != nil {
		return err
	}
	stdout, _ := io.ReadAll(process.Stdout)
	stderr, _ := io.ReadAll(process.Stderr)
	returnCode, waitErr := process.Wait(ctx)
	if waitErr != nil {
		return waitErr
	}
	if returnCode != 0 {
		message := strings.TrimSpace(string(stderr))
		if message == "" {
			message = strings.TrimSpace(string(stdout))
		}
		if message == "" {
			message = fmt.Sprintf("command %q exited with code %d", strings.Join(command, " "), returnCode)
		}
		return errors.New(message)
	}
	return nil
}

func replacePythonBinary(command []string) []string {
	out := append([]string(nil), command...)
	if len(out) > 0 && (out[0] == "python" || out[0] == "python3") {
		out[0] = "/workspace/.venv/bin/python"
	}
	return out
}

func durationOrDefault(timeoutSec int) time.Duration {
	if timeoutSec <= 0 {
		return 45 * time.Minute
	}
	return time.Duration(timeoutSec) * time.Second
}

func defaultFloat(value, fallback float64) float64 {
	if value <= 0 {
		return fallback
	}
	return value
}

func defaultInt(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func estimateModalCostCents(budgetCents int64) int64 {
	if budgetCents <= 0 {
		return 0
	}
	cost := budgetCents / 2
	if cost <= 0 {
		cost = 500
	}
	return cost
}

func remoteBundleExists(workspacePath string) bool {
	required := []string{
		filepath.Join(workspacePath, "outputs", "run_summary.json"),
		filepath.Join(workspacePath, "outputs", "metrics.json"),
		filepath.Join(workspacePath, "outputs", "artifacts_manifest.json"),
	}
	for _, path := range required {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}

func readJSONMap(path string) map[string]any {
	content, err := os.ReadFile(path)
	if err != nil {
		return map[string]any{}
	}
	var payload map[string]any
	if err := json.Unmarshal(content, &payload); err != nil {
		return map[string]any{"raw": string(content)}
	}
	return payload
}

func readSummary(path, failureSummary, status string) string {
	content, err := os.ReadFile(path)
	if err == nil {
		var payload map[string]any
		if json.Unmarshal(content, &payload) == nil {
			if summary, ok := payload["summary"].(string); ok && strings.TrimSpace(summary) != "" {
				return summary
			}
		}
	}
	if failureSummary != "" {
		return failureSummary
	}
	if status == "running" {
		return "Modal sandbox run is still executing."
	}
	return "Modal sandbox run completed."
}

func cloneStringMap(value map[string]string) map[string]string {
	if len(value) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}

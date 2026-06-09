package providers

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/providerstate"
	"github.com/Hrishnugg/AutoLab/internal/storage"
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
	ProviderRunID     string         `json:"provider_run_id"`
	Status            string         `json:"status"`
	Metrics           map[string]any `json:"metrics"`
	CostCents         int64          `json:"cost_cents"`
	CostSource        string         `json:"cost_source"`
	CostObservedAt    *time.Time     `json:"cost_observed_at"`
	StartedAt         *time.Time     `json:"started_at"`
	FinishedAt        *time.Time     `json:"finished_at"`
	ProviderState     string         `json:"provider_state"`
	ProviderObserved  *time.Time     `json:"provider_observed_at"`
	ProviderExitCode  *int           `json:"provider_exit_code"`
	ProviderLastError string         `json:"provider_last_error"`
	Summary           string         `json:"summary"`
	FailureSummary    string         `json:"failure_summary"`
	LogPayload        map[string]any `json:"log_payload"`
	ProviderMetadata  map[string]any `json:"provider_metadata"`
}

type ModalProvider struct {
	client ModalClient
}

func NewModalProvider(cfg ModalConfig) *ModalProvider {
	return &ModalProvider{
		client: newSDKModalClient(cfg),
	}
}

func NewModalProviderWithRunStateStore(cfg ModalConfig, store providerstate.Store) *ModalProvider {
	return &ModalProvider{
		client: newSDKModalClientWithRunStateStore(cfg, store),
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
		ProviderRunID:     response.ProviderRunID,
		Status:            response.Status,
		Metrics:           response.Metrics,
		CostCents:         response.CostCents,
		CostSource:        response.CostSource,
		CostObservedAt:    response.CostObservedAt,
		StartedAt:         response.StartedAt,
		FinishedAt:        response.FinishedAt,
		ProviderState:     response.ProviderState,
		ProviderObserved:  response.ProviderObserved,
		ProviderExitCode:  response.ProviderExitCode,
		ProviderLastError: response.ProviderLastError,
		Summary:           response.Summary,
		FailureSummary:    response.FailureSummary,
		LogPayload:        response.LogPayload,
		ProviderMetadata:  response.ProviderMetadata,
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
	cfg        ModalConfig
	stateStore providerstate.Store

	once   sync.Once
	client *modal.Client
	err    error

	mu   sync.Mutex
	runs map[string]*modalRun
}

const modalOutputRecoveryWindow = 30 * time.Minute

type modalRun struct {
	request           ModalLaunchRequest
	sandbox           *modal.Sandbox
	status            string
	startedAt         *time.Time
	finishedAt        *time.Time
	cancelRequested   bool
	failureSummary    string
	costCents         int64
	costSource        string
	costObservedAt    *time.Time
	providerState     string
	providerObserved  *time.Time
	providerExitCode  *int
	providerLastError string
	reconcileAttempts int
	uploadStats       workspaceBundleStats
}

type workspaceBundleStats struct {
	FileCount int
	SizeBytes int64
	SHA256    string
}

func newSDKModalClient(cfg ModalConfig) ModalClient {
	return newSDKModalClientWithRunStateStore(cfg, nil)
}

func newSDKModalClientWithRunStateStore(cfg ModalConfig, store providerstate.Store) ModalClient {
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
		cfg:        cfg,
		stateStore: store,
		runs:       make(map[string]*modalRun),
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
	sandboxName := modalSandboxName(request.RunID)
	startupCommand := []string{"sh", "-lc", "while [ ! -f /workspace/.autolab_ready ]; do sleep 1; done; exec /bin/sh /workspace/.autolab_run.sh"}
	sandbox, err := client.Sandboxes.Create(ctx, app, image, &modal.SandboxCreateParams{
		CPU:          defaultFloat(request.CPU, c.cfg.CPU),
		MemoryMiB:    defaultInt(request.MemoryMiB, c.cfg.MemoryMiB),
		GPU:          strings.TrimSpace(request.GPU),
		Timeout:      modalSandboxTimeout(request.TimeoutSec),
		Workdir:      "/workspace",
		Command:      startupCommand,
		Env:          cloneStringMap(request.Environment),
		BlockNetwork: strings.EqualFold(strings.TrimSpace(request.NetworkPolicy), "restricted"),
		Secrets:      secrets,
		Name:         sandboxName,
	})
	recoveredExisting := false
	if err != nil {
		if !isModalAlreadyExists(err) {
			return ModalLaunchResponse{}, fmt.Errorf("create modal sandbox: %w", err)
		}
		sandbox, err = client.Sandboxes.FromName(ctx, c.cfg.AppName, sandboxName, &modal.SandboxFromNameParams{
			Environment: strings.TrimSpace(c.cfg.Environment),
		})
		if err != nil {
			return ModalLaunchResponse{}, fmt.Errorf("recover existing modal sandbox %q: %w", sandboxName, err)
		}
		recoveredExisting = true
	}

	tags := modalRunTags(request, sandboxName)
	if err := sandbox.SetTags(ctx, tags); err != nil {
		return ModalLaunchResponse{}, &PreflightError{Message: "tag modal sandbox", Err: err}
	}
	ready, _ := c.remoteFileExists(ctx, sandbox, "/workspace/.autolab_ready")
	uploadStats := workspaceBundleStats{}
	if !ready {
		uploadStats, err = c.uploadWorkspace(ctx, sandbox, request.WorkspacePath)
		if err != nil {
			return ModalLaunchResponse{}, &PreflightError{Message: "upload workspace to modal sandbox", Err: err}
		}
		if err := c.preparePython(ctx, sandbox); err != nil {
			return ModalLaunchResponse{}, &PreflightError{Message: "prepare modal sandbox python environment", Err: err}
		}
		if err := c.writeRunScript(ctx, sandbox, request); err != nil {
			return ModalLaunchResponse{}, &PreflightError{Message: "write modal run script", Err: err}
		}
		if err := c.writeRemoteFile(ctx, sandbox, "/workspace/.autolab_ready", []byte(time.Now().UTC().Format(time.RFC3339))); err != nil {
			return ModalLaunchResponse{}, &PreflightError{Message: "signal modal sandbox readiness", Err: err}
		}
	}

	now := time.Now().UTC()
	run := &modalRun{
		request:          request,
		sandbox:          sandbox,
		status:           "running",
		startedAt:        &now,
		costSource:       "modal_resource_estimate",
		costObservedAt:   &now,
		providerState:    "running",
		providerObserved: &now,
		uploadStats:      uploadStats,
	}
	run.costCents = estimateModalCostCents(run, now)

	c.mu.Lock()
	c.runs[sandbox.SandboxID] = run
	c.mu.Unlock()

	go c.copyProcessStream(sandbox.Stdout, filepath.Join(request.WorkspacePath, "logs", "sandbox_stdout.log"))
	go c.copyProcessStream(sandbox.Stderr, filepath.Join(request.WorkspacePath, "logs", "sandbox_stderr.log"))
	go c.watchForCompletion(run)

	return ModalLaunchResponse{
		ProviderRunID: sandbox.SandboxID,
		Status:        "running",
		Metadata: map[string]any{
			"provider":                   "modal",
			"app_name":                   c.cfg.AppName,
			"environment":                c.cfg.Environment,
			"sandbox_id":                 sandbox.SandboxID,
			"sandbox_name":               sandboxName,
			"base_image":                 defaultString(request.BaseImage, c.cfg.BaseImage),
			"workspace_path":             request.WorkspacePath,
			"network_policy":             request.NetworkPolicy,
			"recovered_existing_sandbox": recoveredExisting,
			"modal_tags":                 tags,
			"cost_source":                "modal_resource_estimate",
			"modal_resources": map[string]any{
				"cpu":          defaultFloat(request.CPU, c.cfg.CPU),
				"memory_mib":   defaultInt(request.MemoryMiB, c.cfg.MemoryMiB),
				"gpu":          strings.TrimSpace(request.GPU),
				"budget_cents": request.BudgetCents,
				"timeout_sec":  request.TimeoutSec,
			},
			"upload_bundle": map[string]any{
				"files":      uploadStats.FileCount,
				"size_bytes": uploadStats.SizeBytes,
				"sha256":     uploadStats.SHA256,
			},
		},
	}, nil
}

func (c *sdkModalClient) GetRun(ctx context.Context, providerRunID string) (ModalRunResponse, error) {
	c.mu.Lock()
	run := c.runs[providerRunID]
	c.mu.Unlock()
	if run == nil {
		rehydrated, err := c.rehydrateRun(ctx, providerRunID)
		if err != nil {
			return ModalRunResponse{}, err
		}
		run = rehydrated
	}

	if err := c.refreshRun(ctx, run); err != nil {
		return ModalRunResponse{}, err
	}
	metrics := readJSONMap(filepath.Join(run.request.WorkspacePath, "outputs", "metrics.json"))
	summary := readSummary(filepath.Join(run.request.WorkspacePath, "outputs", "run_summary.json"), run.failureSummary, run.status)

	return ModalRunResponse{
		ProviderRunID:     providerRunID,
		Status:            run.status,
		Metrics:           metrics,
		CostCents:         run.costCents,
		CostSource:        run.costSource,
		CostObservedAt:    run.costObservedAt,
		StartedAt:         run.startedAt,
		FinishedAt:        run.finishedAt,
		ProviderState:     run.providerState,
		ProviderObserved:  run.providerObserved,
		ProviderExitCode:  run.providerExitCode,
		ProviderLastError: run.providerLastError,
		Summary:           summary,
		FailureSummary:    run.failureSummary,
		LogPayload: map[string]any{
			"provider":       "modal",
			"sandbox_id":     providerRunID,
			"workspace_path": run.request.WorkspacePath,
			"app_name":       c.cfg.AppName,
			"network_policy": run.request.NetworkPolicy,
		},
		ProviderMetadata: map[string]any{
			"provider":                    "modal",
			"app_name":                    c.cfg.AppName,
			"environment":                 c.cfg.Environment,
			"sandbox_id":                  providerRunID,
			"base_image":                  run.request.BaseImage,
			"cost_source":                 run.costSource,
			"provider_observed_state":     run.providerState,
			"provider_reconcile_attempts": run.reconcileAttempts,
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
		rehydrated, err := c.rehydrateRun(ctx, providerRunID)
		if err != nil {
			return err
		}
		run = rehydrated
		c.mu.Lock()
		run.cancelRequested = true
		c.mu.Unlock()
	}

	if _, err := run.sandbox.Terminate(ctx, nil); err != nil {
		if isModalNotFound(err) {
			return fmt.Errorf("modal sandbox %q not found: %w", providerRunID, ErrProviderRunNotFound)
		}
		return fmt.Errorf("terminate modal sandbox: %w", err)
	}
	finishedAt := time.Now().UTC()
	run.status = "cancelled"
	run.finishedAt = &finishedAt
	run.failureSummary = "Run cancelled by operator."
	run.providerState = "cancelled"
	run.providerObserved = &finishedAt
	run.costSource = "modal_resource_estimate"
	run.costObservedAt = &finishedAt
	run.costCents = estimateModalCostCents(run, finishedAt)
	c.recordRunState(ctx, run)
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

func (c *sdkModalClient) uploadWorkspace(ctx context.Context, sandbox *modal.Sandbox, workspacePath string) (workspaceBundleStats, error) {
	bundle, stats, err := createWorkspaceBundle(workspacePath)
	if err != nil {
		return workspaceBundleStats{}, err
	}
	if err := c.writeRemoteFile(ctx, sandbox, "/tmp/autolab_workspace.tar", bundle); err != nil {
		return workspaceBundleStats{}, err
	}
	if err := execAndExpectZero(ctx, sandbox, []string{"mkdir", "-p", "/workspace"}); err != nil {
		return workspaceBundleStats{}, err
	}
	if err := execAndExpectZero(ctx, sandbox, []string{"python", "-m", "tarfile", "-e", "/tmp/autolab_workspace.tar", "/workspace"}); err != nil {
		return workspaceBundleStats{}, err
	}
	return stats, nil
}

func (c *sdkModalClient) writeRunScript(ctx context.Context, sandbox *modal.Sandbox, request ModalLaunchRequest) error {
	command := replacePythonBinary(request.Command)
	commandLine := shellQuoteArgs(command)
	if timeoutSec := commandTimeoutSeconds(request.TimeoutSec); timeoutSec > 0 {
		commandLine = fmt.Sprintf("timeout %ds %s", timeoutSec, commandLine)
	}
	script := strings.Join([]string{
		"#!/bin/sh",
		"set +e",
		"cd /workspace",
		"mkdir -p /workspace/logs /workspace/outputs /workspace/patches",
		commandLine + " > /workspace/logs/stdout.log 2> /workspace/logs/stderr.log",
		"code=$?",
		"date -u +%Y-%m-%dT%H:%M:%SZ > /workspace/.autolab_finished_at",
		"printf \"%s\" \"$code\" > /workspace/.autolab_exit_code",
		fmt.Sprintf("sleep %d", int(modalOutputRecoveryWindow.Seconds())),
		"exit \"$code\"",
		"",
	}, "\n")
	if err := c.writeRemoteFile(ctx, sandbox, "/workspace/.autolab_run.sh", []byte(script)); err != nil {
		return err
	}
	return execAndExpectZero(ctx, sandbox, []string{"chmod", "+x", "/workspace/.autolab_run.sh"})
}

func (c *sdkModalClient) watchForCompletion(run *modalRun) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		if run.cancelRequested {
			return
		}
		if err := c.refreshRun(context.Background(), run); err == nil && isTerminalProviderStatus(run.status) {
			if run.sandbox != nil {
				_, _ = run.sandbox.Terminate(context.Background(), nil)
			}
			return
		}
		select {
		case <-ticker.C:
		}
	}
}

func (c *sdkModalClient) refreshRun(ctx context.Context, run *modalRun) error {
	if run == nil || run.sandbox == nil {
		return fmt.Errorf("modal run not attached: %w", ErrProviderRunNotFound)
	}

	now := time.Now().UTC()
	run.providerObserved = &now
	run.providerState = "running"
	run.providerLastError = ""

	exitCode, finishedAt, markerErr := c.readExitMarker(ctx, run.sandbox)
	if markerErr == nil && exitCode != nil {
		c.finalizeRun(ctx, run, *exitCode, finishedAt)
	} else {
		pollExitCode, err := run.sandbox.Poll(ctx)
		if err != nil {
			if isModalNotFound(err) {
				return fmt.Errorf("modal sandbox %q not found: %w", run.sandbox.SandboxID, ErrProviderRunNotFound)
			}
			run.providerLastError = err.Error()
			return fmt.Errorf("poll modal sandbox: %w", err)
		}
		if pollExitCode != nil {
			c.finalizeRun(ctx, run, *pollExitCode, nil)
		}
	}

	run.costSource = "modal_resource_estimate"
	run.costObservedAt = &now
	run.costCents = estimateModalCostCents(run, now)
	c.recordRunState(ctx, run)
	return nil
}

func (c *sdkModalClient) finalizeRun(ctx context.Context, run *modalRun, exitCode int, finishedAt *time.Time) {
	now := time.Now().UTC()
	if finishedAt == nil {
		finishedAt = &now
	}
	run.finishedAt = finishedAt
	run.providerExitCode = &exitCode
	run.providerObserved = &now

	switch {
	case run.cancelRequested:
		run.status = "cancelled"
		run.providerState = "cancelled"
		run.failureSummary = "Run cancelled by operator."
	case exitCode == 0:
		if syncErr := c.syncOutputs(ctx, run); syncErr != nil {
			run.status = "failed"
			run.providerState = "failed"
			run.providerLastError = syncErr.Error()
			run.failureSummary = syncErr.Error()
		} else if remoteBundleExists(run.request.WorkspacePath) {
			run.status = "succeeded"
			run.providerState = "succeeded"
			run.failureSummary = ""
		} else {
			run.status = "failed"
			run.providerState = "failed"
			run.failureSummary = "modal run completed without required output bundle"
		}
	case exitCode == 124:
		_ = c.syncOutputs(ctx, run)
		run.status = "timed_out"
		run.providerState = "timed_out"
		run.failureSummary = "modal run timed out"
	case exitCode == 137:
		_ = c.syncOutputs(ctx, run)
		run.status = "cancelled"
		run.providerState = "cancelled"
		run.failureSummary = "modal sandbox was terminated"
	default:
		_ = c.syncOutputs(ctx, run)
		run.status = "failed"
		run.providerState = "failed"
		run.failureSummary = fmt.Sprintf("modal process exited with code %d", exitCode)
	}
}

func (c *sdkModalClient) syncOutputs(ctx context.Context, run *modalRun) error {
	paths := []string{
		"/workspace/outputs/run_summary.json",
		"/workspace/outputs/metrics.json",
		"/workspace/outputs/artifacts_manifest.json",
		"/workspace/outputs/eval_log.json",
		"/workspace/logs/stdout.log",
		"/workspace/logs/stderr.log",
	}
	for _, remotePath := range paths {
		content, err := c.readRemoteFile(ctx, run.sandbox, remotePath)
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

	const chunkSize = 1 << 20
	for len(data) > 0 {
		chunk := data
		if len(chunk) > chunkSize {
			chunk = data[:chunkSize]
		}
		if _, err := file.Write(chunk); err != nil {
			return err
		}
		data = data[len(chunk):]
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

func (c *sdkModalClient) rehydrateRun(ctx context.Context, providerRunID string) (*modalRun, error) {
	if c.stateStore == nil {
		return nil, fmt.Errorf("modal sandbox %q not found: %w", providerRunID, ErrProviderRunNotFound)
	}
	state, err := c.stateStore.GetProviderRunState(ctx, "modal", providerRunID)
	if err != nil {
		if errors.Is(err, providerstate.ErrRunNotFound) {
			return nil, fmt.Errorf("modal sandbox %q not found: %w", providerRunID, ErrProviderRunNotFound)
		}
		return nil, err
	}
	client, err := c.ensureClient()
	if err != nil {
		return nil, err
	}
	sandbox, err := client.Sandboxes.FromID(ctx, providerRunID)
	if err != nil {
		c.recordStateError(ctx, state, err)
		if isModalNotFound(err) {
			return nil, fmt.Errorf("modal sandbox %q not found: %w", providerRunID, ErrProviderRunNotFound)
		}
		return nil, fmt.Errorf("rehydrate modal sandbox %q: %w", providerRunID, err)
	}

	request := modalRequestFromState(c.cfg, state)
	attempts := state.ProviderReconcileAttempts + 1
	now := time.Now().UTC()
	run := &modalRun{
		request:           request,
		sandbox:           sandbox,
		status:            state.Status,
		startedAt:         state.StartedAt,
		finishedAt:        state.FinishedAt,
		costCents:         state.CostCents,
		costSource:        state.CostSource,
		costObservedAt:    state.CostObservedAt,
		providerState:     state.ProviderObservedState,
		providerObserved:  state.ProviderObservedAt,
		providerExitCode:  state.ProviderExitCode,
		providerLastError: "",
		reconcileAttempts: attempts,
	}
	if run.startedAt == nil {
		run.startedAt = &now
	}
	if strings.TrimSpace(run.status) == "" {
		run.status = "running"
	}
	if strings.TrimSpace(run.costSource) == "" {
		run.costSource = "modal_resource_estimate"
	}
	run.costCents = estimateModalCostCents(run, now)
	run.costObservedAt = &now
	run.providerObserved = &now
	if run.providerState == "" {
		run.providerState = run.status
	}

	c.mu.Lock()
	c.runs[providerRunID] = run
	c.mu.Unlock()
	c.recordRunState(ctx, run)
	return run, nil
}

func (c *sdkModalClient) recordStateError(ctx context.Context, state providerstate.RunState, err error) {
	if c.stateStore == nil {
		return
	}
	attempts := state.ProviderReconcileAttempts + 1
	now := time.Now().UTC()
	_ = c.stateStore.RecordProviderRunState(ctx, providerstate.RunStateUpdate{
		ProviderName:              "modal",
		ProviderRunID:             state.ProviderRunID,
		ProviderObservedState:     state.ProviderObservedState,
		ProviderObservedAt:        &now,
		ProviderReconcileAttempts: &attempts,
		ProviderLastError:         err.Error(),
		ProviderMetadata: map[string]any{
			"last_reconcile_error": err.Error(),
		},
	})
}

func (c *sdkModalClient) recordRunState(ctx context.Context, run *modalRun) {
	if c.stateStore == nil || run == nil || run.sandbox == nil {
		return
	}
	now := time.Now().UTC()
	if run.providerObserved == nil {
		run.providerObserved = &now
	}
	if run.costObservedAt == nil {
		run.costObservedAt = &now
	}
	_ = c.stateStore.RecordProviderRunState(ctx, providerstate.RunStateUpdate{
		ProviderName:              "modal",
		ProviderRunID:             run.sandbox.SandboxID,
		ProviderObservedState:     run.providerState,
		ProviderObservedAt:        run.providerObserved,
		ProviderExitCode:          run.providerExitCode,
		ProviderReconcileAttempts: &run.reconcileAttempts,
		ProviderLastError:         run.providerLastError,
		CostCents:                 &run.costCents,
		CostSource:                run.costSource,
		CostObservedAt:            run.costObservedAt,
		ProviderMetadata: map[string]any{
			"provider_observed_state":     run.providerState,
			"provider_reconcile_attempts": run.reconcileAttempts,
			"cost_source":                 run.costSource,
		},
	})
}

func (c *sdkModalClient) readExitMarker(ctx context.Context, sandbox *modal.Sandbox) (*int, *time.Time, error) {
	content, err := c.readRemoteFile(ctx, sandbox, "/workspace/.autolab_exit_code")
	if err != nil {
		return nil, nil, err
	}
	value := strings.TrimSpace(string(content))
	var code int
	if _, err := fmt.Sscanf(value, "%d", &code); err != nil {
		return nil, nil, fmt.Errorf("parse modal exit marker %q: %w", value, err)
	}
	var finishedAt *time.Time
	if tsContent, err := c.readRemoteFile(ctx, sandbox, "/workspace/.autolab_finished_at"); err == nil {
		if parsed, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(string(tsContent))); parseErr == nil {
			finishedAt = &parsed
		}
	}
	return &code, finishedAt, nil
}

func (c *sdkModalClient) remoteFileExists(ctx context.Context, sandbox *modal.Sandbox, remotePath string) (bool, error) {
	file, err := sandbox.Open(ctx, remotePath, "r")
	if err != nil {
		return false, err
	}
	if err := file.Close(); err != nil {
		return false, err
	}
	return true, nil
}

func createWorkspaceBundle(workspacePath string) ([]byte, workspaceBundleStats, error) {
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)

	stats := workspaceBundleStats{}
	hasher := sha256.New()
	err := filepath.Walk(workspacePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(workspacePath, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		if shouldExcludeWorkspacePath(relative) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relative)
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		if _, err := io.Copy(io.MultiWriter(writer, hasher), file); err != nil {
			_ = file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
		stats.FileCount++
		stats.SizeBytes += info.Size()
		return nil
	})
	if err != nil {
		return nil, workspaceBundleStats{}, fmt.Errorf("create workspace bundle: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, workspaceBundleStats{}, fmt.Errorf("close workspace bundle: %w", err)
	}
	stats.SHA256 = hex.EncodeToString(hasher.Sum(nil))
	return buffer.Bytes(), stats, nil
}

func shouldExcludeWorkspacePath(relative string) bool {
	relative = filepath.ToSlash(strings.TrimPrefix(relative, "./"))
	first := strings.Split(relative, "/")[0]
	switch first {
	case ".git", ".venv", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", "outputs", "logs", "patches":
		return true
	default:
		return strings.HasSuffix(relative, ".pyc")
	}
}

func modalRequestFromState(cfg ModalConfig, state providerstate.RunState) ModalLaunchRequest {
	metadata := state.ProviderMetadata
	workspacePath := stringFromMap(metadata, "workspace_path")
	if workspacePath == "" {
		workspacePath = workspacePathFromURI(state.WorkspaceURI)
	}
	resources := mapFromMap(metadata, "modal_resources")
	return ModalLaunchRequest{
		RunID:         state.RunID,
		ExperimentID:  state.ExperimentID,
		WorkspacePath: workspacePath,
		BaseImage:     firstNonEmpty(stringFromMap(metadata, "base_image"), cfg.BaseImage),
		CPU:           floatFromMap(resources, "cpu", cfg.CPU),
		MemoryMiB:     intFromMap(resources, "memory_mib", cfg.MemoryMiB),
		GPU:           stringFromMap(resources, "gpu"),
		BudgetCents:   int64FromMap(resources, "budget_cents", 0),
		TimeoutSec:    intFromMap(resources, "timeout_sec", 0),
		NetworkPolicy: stringFromMap(metadata, "network_policy"),
	}
}

func modalSandboxName(runID string) string {
	clean := strings.ToLower(strings.TrimSpace(runID))
	clean = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(clean, "-")
	clean = strings.Trim(clean, "-")
	if clean == "" {
		clean = "run"
	}
	if len(clean) > 50 {
		clean = clean[:50]
	}
	return "autolab-" + clean
}

func modalRunTags(request ModalLaunchRequest, sandboxName string) map[string]string {
	return map[string]string{
		"autolab_run_id":        strings.TrimSpace(request.RunID),
		"autolab_experiment_id": strings.TrimSpace(request.ExperimentID),
		"autolab_thread_id":     strings.TrimSpace(request.ThreadID),
		"autolab_provider":      "modal",
		"autolab_sandbox_name":  sandboxName,
	}
}

func isModalAlreadyExists(err error) bool {
	var target modal.AlreadyExistsError
	return errors.As(err, &target)
}

func isModalNotFound(err error) bool {
	var target modal.NotFoundError
	return errors.As(err, &target)
}

func isTerminalProviderStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "succeeded", "failed", "cancelled", "timed_out":
		return true
	default:
		return false
	}
}

func shellQuoteArgs(args []string) string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		out = append(out, shellQuote(arg))
	}
	return strings.Join(out, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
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

func modalSandboxTimeout(timeoutSec int) time.Duration {
	return durationOrDefault(timeoutSec) + modalOutputRecoveryWindow + time.Minute
}

func commandTimeoutSeconds(timeoutSec int) int {
	if timeoutSec <= 0 {
		return int((45 * time.Minute).Seconds())
	}
	return timeoutSec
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

func estimateModalCostCents(run *modalRun, observedAt time.Time) int64 {
	if run == nil {
		return 0
	}
	startedAt := observedAt
	if run.startedAt != nil {
		startedAt = *run.startedAt
	}
	finishedAt := observedAt
	if run.finishedAt != nil {
		finishedAt = *run.finishedAt
	}
	seconds := finishedAt.Sub(startedAt).Seconds()
	if seconds < 0 {
		seconds = 0
	}
	cpu := defaultFloat(run.request.CPU, 2)
	memoryGiB := float64(defaultInt(run.request.MemoryMiB, 4096)) / 1024
	gpuMultiplier := 0.0
	if strings.TrimSpace(run.request.GPU) != "" {
		gpuMultiplier = 12.0
	}
	// Conservative internal estimate only. Modal billing reports remain the
	// exact source of truth once tag-attributed billing data is available.
	centsPerResourceHour := 6.0
	estimated := ((cpu + memoryGiB*0.25 + gpuMultiplier) * centsPerResourceHour * seconds) / 3600
	if estimated > 0 && estimated < 1 {
		return 1
	}
	return int64(estimated)
}

func workspacePathFromURI(uri string) string {
	trimmed := strings.TrimSpace(uri)
	if !strings.HasPrefix(trimmed, "file://") {
		return trimmed
	}
	path, err := storage.PathFromFileURI(trimmed)
	if err != nil {
		return strings.TrimPrefix(trimmed, "file://")
	}
	return path
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func stringFromMap(values map[string]any, key string) string {
	if values == nil {
		return ""
	}
	if value, ok := values[key].(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func mapFromMap(values map[string]any, key string) map[string]any {
	if values == nil {
		return map[string]any{}
	}
	if value, ok := values[key].(map[string]any); ok {
		return value
	}
	return map[string]any{}
}

func floatFromMap(values map[string]any, key string, fallback float64) float64 {
	if values == nil {
		return fallback
	}
	switch value := values[key].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	case json.Number:
		if parsed, err := value.Float64(); err == nil {
			return parsed
		}
	}
	return fallback
}

func intFromMap(values map[string]any, key string, fallback int) int {
	if values == nil {
		return fallback
	}
	switch value := values[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return int(parsed)
		}
	}
	return fallback
}

func int64FromMap(values map[string]any, key string, fallback int64) int64 {
	if values == nil {
		return fallback
	}
	switch value := values[key].(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case int:
		return int64(value)
	case json.Number:
		if parsed, err := value.Int64(); err == nil {
			return parsed
		}
	}
	return fallback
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

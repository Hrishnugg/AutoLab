package providers

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrPauseUnsupported = errors.New("pause unsupported")

// ErrProviderRunNotFound is returned by provider GetRun implementations when
// the referenced run identifier can no longer be resolved (sandbox GC'd,
// cluster forgot the job, etc.). The engineer sync loop treats this as a
// recoverable terminal signal rather than a 500: the run is marked failed
// with failure_class="provider_run_expired" so operators can rerun.
var ErrProviderRunNotFound = errors.New("provider run not found")

type PreflightError struct {
	Message string
	Err     error
}

func (e *PreflightError) Error() string {
	if e == nil {
		return "preflight failed"
	}
	if e.Message != "" && e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "preflight failed"
}

func (e *PreflightError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func IsPreflightError(err error) bool {
	var target *PreflightError
	return errors.As(err, &target)
}

type ProviderCapabilities struct {
	SupportsPause           bool
	SupportsLocalWorkspaces bool
	SupportsRemoteExecution bool
}

type ComputeProvider interface {
	Name() string
	Capabilities() ProviderCapabilities
	LaunchRun(context.Context, MaterializedRunSpec) (ProviderRun, error)
	GetRun(context.Context, string) (ProviderRunStatus, error)
	CancelRun(context.Context, string) error
	PauseRun(context.Context, string) error
}

type MaterializedRunSpec struct {
	RunID           string
	ExperimentID    string
	ProposalID      string
	ThreadID        string
	TemplateName    string
	WorkspacePath   string
	BaseImage       string
	Command         []string
	Environment     map[string]string
	CPU             float64
	MemoryMiB       int
	GPU             string
	Timeout         time.Duration
	BudgetCents     int64
	NetworkPolicy   string
	SecretRefs      []string
	ExpectedOutputs []string
	Spec            map[string]any
}

type ProviderRun struct {
	ProviderRunID string
	Status        string
	Metadata      map[string]any
}

type ProviderRunStatus struct {
	ProviderRunID     string
	Status            string
	Metrics           map[string]any
	CostCents         int64
	CostSource        string
	CostObservedAt    *time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
	ProviderState     string
	ProviderObserved  *time.Time
	ProviderExitCode  *int
	ProviderLastError string
	LogPayload        map[string]any
	Summary           string
	FailureSummary    string
	ProviderMetadata  map[string]any
}

type Registry struct {
	byName map[string]ComputeProvider
}

func NewRegistry(providers ...ComputeProvider) *Registry {
	byName := make(map[string]ComputeProvider, len(providers))
	for _, provider := range providers {
		if provider == nil {
			continue
		}
		byName[provider.Name()] = provider
	}
	return &Registry{byName: byName}
}

func (r *Registry) Get(name string) (ComputeProvider, error) {
	if r == nil {
		return nil, fmt.Errorf("provider registry not configured")
	}

	provider, ok := r.byName[name]
	if !ok {
		return nil, fmt.Errorf("compute provider %q not configured", name)
	}

	return provider, nil
}

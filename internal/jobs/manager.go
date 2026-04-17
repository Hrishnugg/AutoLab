package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Hrishnugg/AutoLab/internal/live"
	"github.com/Hrishnugg/AutoLab/internal/research"
)

var ErrPersistentStoreNotConfigured = errors.New("persistent job store not configured")

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type Snapshot struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	Result     any        `json:"result,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type PersistedHandler func(context.Context, json.RawMessage) (any, error)

type workflowRunIDKey struct{}

type Manager struct {
	logger *slog.Logger
	store  *research.Store
	live   *live.Broker

	pollInterval time.Duration
	workerCount  int
	wakeCh       chan struct{}

	handlersMu sync.RWMutex
	handlers   map[string]PersistedHandler

	mu    sync.RWMutex
	jobs  map[string]Snapshot
	order []string
}

func NewManager(logger *slog.Logger, stores ...*research.Store) *Manager {
	var store *research.Store
	if len(stores) > 0 {
		store = stores[0]
	}

	return &Manager{
		logger:       logger,
		store:        store,
		pollInterval: time.Second,
		workerCount:  3,
		wakeCh:       make(chan struct{}, 1),
		handlers:     make(map[string]PersistedHandler),
		jobs:         make(map[string]Snapshot),
		order:        make([]string, 0),
	}
}

func (m *Manager) WithLiveBroker(broker *live.Broker) *Manager {
	m.live = broker
	return m
}

func (m *Manager) Register(kind string, handler PersistedHandler) {
	kind = strings.TrimSpace(kind)
	if kind == "" || handler == nil {
		return
	}

	m.handlersMu.Lock()
	defer m.handlersMu.Unlock()
	m.handlers[kind] = handler
}

func (m *Manager) Submit(kind string, run func(context.Context) (any, error)) Snapshot {
	snapshot := Snapshot{
		ID:        uuid.NewString(),
		Kind:      kind,
		Status:    StatusQueued,
		CreatedAt: time.Now().UTC(),
	}

	m.mu.Lock()
	m.jobs[snapshot.ID] = snapshot
	m.order = append([]string{snapshot.ID}, m.order...)
	m.mu.Unlock()

	m.publishMemoryJobEvent(snapshot, "job_queued")
	go m.executeMemory(snapshot.ID, run)

	return snapshot
}

func (m *Manager) SubmitPersisted(ctx context.Context, kind string, payload any) (Snapshot, error) {
	if m.store == nil {
		return Snapshot{}, ErrPersistentStoreNotConfigured
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return Snapshot{}, fmt.Errorf("marshal job payload: %w", err)
	}

	run, err := m.store.CreateWorkflowRun(ctx, research.CreateWorkflowRunParams{
		WorkflowKind:     kind,
		TargetKind:       "system",
		InputPayloadJSON: data,
	})
	if err != nil {
		return Snapshot{}, err
	}

	m.signalWake()
	return snapshotFromWorkflowRun(run), nil
}

func (m *Manager) GetContext(ctx context.Context, id string) (Snapshot, bool, error) {
	if m.store != nil {
		run, ok, err := m.store.GetWorkflowRun(ctx, id)
		if err != nil {
			return Snapshot{}, false, err
		}
		if !ok {
			return Snapshot{}, false, nil
		}
		return snapshotFromWorkflowRun(run), true, nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	snapshot, ok := m.jobs[id]
	if !ok {
		return Snapshot{}, false, nil
	}

	return cloneSnapshot(snapshot), true, nil
}

func (m *Manager) Get(id string) (Snapshot, bool) {
	snapshot, ok, _ := m.GetContext(context.Background(), id)
	return snapshot, ok
}

func (m *Manager) ListContext(ctx context.Context, limit int) ([]Snapshot, error) {
	if m.store != nil {
		runs, err := m.store.ListWorkflowRuns(ctx, limit)
		if err != nil {
			return nil, err
		}

		out := make([]Snapshot, 0, len(runs))
		for _, run := range runs {
			out = append(out, snapshotFromWorkflowRun(run))
		}
		return out, nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	if limit <= 0 {
		limit = 20
	}

	ids := m.order
	if len(ids) > limit {
		ids = ids[:limit]
	}

	out := make([]Snapshot, 0, len(ids))
	for _, id := range ids {
		snapshot, ok := m.jobs[id]
		if !ok {
			continue
		}
		out = append(out, cloneSnapshot(snapshot))
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})

	return out, nil
}

func (m *Manager) List(limit int) []Snapshot {
	snapshots, _ := m.ListContext(context.Background(), limit)
	return snapshots
}

func (m *Manager) Run(ctx context.Context) {
	if m.store == nil {
		<-ctx.Done()
		return
	}

	kinds := m.registeredKinds()
	if len(kinds) == 0 {
		<-ctx.Done()
		return
	}

	if err := m.store.RequeueRunningWorkflowRuns(ctx, kinds); err != nil && m.logger != nil {
		m.logger.Error("failed to requeue workflow jobs on startup", "error", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < m.workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.workerLoop(ctx)
		}()
	}

	<-ctx.Done()
	wg.Wait()
}

func (m *Manager) workerLoop(ctx context.Context) {
	ticker := time.NewTicker(m.pollInterval)
	defer ticker.Stop()

	for {
		if err := m.processAvailable(ctx); err != nil && m.logger != nil && ctx.Err() == nil {
			m.logger.Error("workflow job worker failed", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-m.wakeCh:
		}
	}
}

func (m *Manager) processAvailable(ctx context.Context) error {
	kinds := m.registeredKinds()
	if len(kinds) == 0 {
		return nil
	}

	for {
		run, ok, err := m.store.ClaimNextWorkflowRun(ctx, kinds)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		m.executePersisted(ctx, run)
	}
}

func (m *Manager) executePersisted(ctx context.Context, run research.WorkflowRun) {
	handler, ok := m.handlerForKind(run.WorkflowKind)
	if !ok {
		failureClass, failureStage, retryable, recommendedAction := classifyWorkflowFailure(run.WorkflowKind, errors.New("no registered job handler"))
		completeCtx, cancel := completionContext(ctx)
		defer cancel()
		_ = m.store.CompleteWorkflowRun(completeCtx, research.CompleteWorkflowRunParams{
			ID:                        run.ID,
			Status:                    StatusFailed,
			Error:                     "no registered job handler",
			FailureClass:              failureClass,
			FailureStage:              failureStage,
			Retryable:                 retryable,
			RecommendedOperatorAction: recommendedAction,
		})
		return
	}

	var (
		result any
		err    error
	)
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("job handler panic: %v", recovered)
		}

		if shouldRequeueOnShutdown(ctx, err) {
			completeCtx, cancel := completionContext(ctx)
			defer cancel()
			if requeueErr := m.store.RequeueWorkflowRun(completeCtx, run.ID); requeueErr != nil {
				if m.logger != nil {
					m.logger.Error("failed to requeue workflow job during shutdown", "job_id", run.ID, "error", requeueErr)
				}
			} else if m.logger != nil {
				m.logger.Info("requeued workflow job during shutdown", "job_id", run.ID, "kind", run.WorkflowKind)
			}
			return
		}

		outputJSON := json.RawMessage(`{}`)
		if err == nil && result != nil {
			data, marshalErr := json.Marshal(result)
			if marshalErr != nil {
				err = fmt.Errorf("marshal job result: %w", marshalErr)
			} else {
				outputJSON = data
			}
		}

		status := StatusSucceeded
		errorText := ""
		failureClass := ""
		failureStage := ""
		retryable := false
		recommendedAction := ""
		if err != nil {
			status = StatusFailed
			errorText = err.Error()
			failureClass, failureStage, retryable, recommendedAction = classifyWorkflowFailure(run.WorkflowKind, err)
		}

		completeCtx, cancel := completionContext(ctx)
		defer cancel()
		if completeErr := m.store.CompleteWorkflowRun(completeCtx, research.CompleteWorkflowRunParams{
			ID:                        run.ID,
			Status:                    status,
			OutputPayloadJSON:         outputJSON,
			Error:                     errorText,
			FailureClass:              failureClass,
			FailureStage:              failureStage,
			Retryable:                 retryable,
			RecommendedOperatorAction: recommendedAction,
		}); completeErr != nil && m.logger != nil {
			m.logger.Error("failed to persist workflow job completion", "job_id", run.ID, "error", completeErr)
		}

		if m.logger != nil {
			m.logger.Info("async job finished", "job_id", run.ID, "kind", run.WorkflowKind, "status", status)
		}
	}()

	ctx = WithWorkflowRunID(ctx, run.ID)
	result, err = handler(ctx, run.InputPayloadJSON)
}

func WithWorkflowRunID(ctx context.Context, workflowRunID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	workflowRunID = strings.TrimSpace(workflowRunID)
	if workflowRunID == "" {
		return ctx
	}
	return context.WithValue(ctx, workflowRunIDKey{}, workflowRunID)
}

func WorkflowRunID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	value, _ := ctx.Value(workflowRunIDKey{}).(string)
	return strings.TrimSpace(value)
}

func completionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx.Err() == nil {
		return ctx, func() {}
	}
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func shouldRequeueOnShutdown(ctx context.Context, err error) bool {
	if ctx.Err() == nil || err == nil {
		return false
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func classifyWorkflowFailure(workflowKind string, err error) (string, string, bool, string) {
	if err == nil {
		return "", "", false, ""
	}

	stage := workflowFailureStage(workflowKind)
	message := strings.ToLower(strings.TrimSpace(err.Error()))

	switch {
	case strings.Contains(message, "no registered job handler"):
		return "configuration", "dispatch", false, "register_handler_or_disable_workflow"
	case strings.Contains(message, "deadline exceeded"),
		strings.Contains(message, "timed out"),
		strings.Contains(message, "timeout"):
		return "timeout", stage, true, "inspect_logs_and_retry"
	case strings.Contains(message, "context canceled"),
		strings.Contains(message, "context cancelled"),
		strings.Contains(message, "cancelled"),
		strings.Contains(message, "canceled"):
		return "operator_cancelled", stage, true, "rerun_after_review"
	case strings.Contains(message, "memory"),
		strings.Contains(message, "oom"):
		return "resource", stage, true, "increase_budget_or_memory"
	case strings.Contains(message, "invalid"),
		strings.Contains(message, "decode"),
		strings.Contains(message, "unmarshal"),
		strings.Contains(message, "marshal"),
		strings.Contains(message, "payload"):
		return "input", stage, false, "fix_input_and_retry"
	case strings.Contains(message, "not configured"),
		strings.Contains(message, "unsupported"),
		strings.Contains(message, "permission denied"),
		strings.Contains(message, "unauthorized"),
		strings.Contains(message, "forbidden"):
		return "configuration", stage, true, "fix_configuration_or_retry"
	default:
		return "execution", stage, true, "inspect_logs"
	}
}

func workflowFailureStage(workflowKind string) string {
	kind := strings.ToLower(strings.TrimSpace(workflowKind))

	switch {
	case kind == "scout",
		kind == "discovery_sync",
		kind == "web_discovery",
		kind == "source_scan",
		kind == "corroborate",
		kind == "hydrate_paper",
		kind == "merge_candidate":
		return "discovery"
	case kind == "architect",
		kind == "architect_thread_plan":
		return "planning"
	case kind == "review":
		return "review"
	case kind == "council",
		kind == "strategic_council":
		return "governance"
	case kind == "manifest_refresh":
		return "manifest"
	case strings.HasPrefix(kind, "taste_"):
		return "taste"
	case strings.Contains(kind, "memory"):
		return "memory"
	default:
		return "execution"
	}
}

func (m *Manager) executeMemory(id string, run func(context.Context) (any, error)) {
	now := time.Now().UTC()

	m.mu.Lock()
	snapshot := m.jobs[id]
	snapshot.Status = StatusRunning
	snapshot.StartedAt = &now
	m.jobs[id] = snapshot
	m.mu.Unlock()
	m.publishMemoryJobEvent(snapshot, "job_status_changed")

	result, err := run(context.Background())

	finished := time.Now().UTC()

	m.mu.Lock()
	snapshot = m.jobs[id]
	snapshot.FinishedAt = &finished
	if err != nil {
		snapshot.Status = StatusFailed
		snapshot.Error = err.Error()
	} else {
		snapshot.Status = StatusSucceeded
		snapshot.Result = cloneValue(result)
	}
	m.jobs[id] = snapshot
	m.mu.Unlock()
	m.publishMemoryJobEvent(snapshot, "job_status_changed")

	if m.logger != nil {
		m.logger.Info("async job finished", "job_id", id, "kind", snapshot.Kind, "status", snapshot.Status)
	}
}

func (m *Manager) registeredKinds() []string {
	m.handlersMu.RLock()
	defer m.handlersMu.RUnlock()

	out := make([]string, 0, len(m.handlers))
	for kind := range m.handlers {
		out = append(out, kind)
	}
	sort.Strings(out)
	return out
}

func (m *Manager) handlerForKind(kind string) (PersistedHandler, bool) {
	m.handlersMu.RLock()
	defer m.handlersMu.RUnlock()

	handler, ok := m.handlers[kind]
	return handler, ok
}

func (m *Manager) signalWake() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func snapshotFromWorkflowRun(run research.WorkflowRun) Snapshot {
	return Snapshot{
		ID:         run.ID,
		Kind:       run.WorkflowKind,
		Status:     run.Status,
		Error:      strings.TrimSpace(run.Error),
		Result:     decodeJSONValue(run.OutputPayloadJSON),
		CreatedAt:  run.CreatedAt,
		StartedAt:  run.StartedAt,
		FinishedAt: run.FinishedAt,
	}
}

func (m *Manager) publishMemoryJobEvent(snapshot Snapshot, reason string) {
	if m == nil || m.live == nil || snapshot.ID == "" {
		return
	}
	m.live.Publish(live.NewUpdate(reason, []string{live.TopicJobs, live.TopicControlPlane}, live.Ref{
		Kind: live.RefJob,
		ID:   snapshot.ID,
	}))
}

func decodeJSONValue(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil
	}

	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

func cloneSnapshot(snapshot Snapshot) Snapshot {
	snapshot.Result = cloneValue(snapshot.Result)
	return snapshot
}

func cloneValue(value any) any {
	if value == nil {
		return nil
	}

	data, err := json.Marshal(value)
	if err != nil {
		return value
	}

	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		return value
	}

	return out
}

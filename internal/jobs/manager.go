package jobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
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

type Manager struct {
	logger *slog.Logger

	mu    sync.RWMutex
	jobs  map[string]Snapshot
	order []string
}

func NewManager(logger *slog.Logger) *Manager {
	return &Manager{
		logger: logger,
		jobs:   make(map[string]Snapshot),
		order:  make([]string, 0),
	}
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

	go m.execute(snapshot.ID, run)

	return snapshot
}

func (m *Manager) Get(id string) (Snapshot, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	snapshot, ok := m.jobs[id]
	if !ok {
		return Snapshot{}, false
	}

	return cloneSnapshot(snapshot), true
}

func (m *Manager) List(limit int) []Snapshot {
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

	return out
}

func (m *Manager) execute(id string, run func(context.Context) (any, error)) {
	now := time.Now().UTC()

	m.mu.Lock()
	snapshot := m.jobs[id]
	snapshot.Status = StatusRunning
	snapshot.StartedAt = &now
	m.jobs[id] = snapshot
	m.mu.Unlock()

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

	if m.logger != nil {
		m.logger.Info("async job finished", "job_id", id, "kind", snapshot.Kind, "status", snapshot.Status)
	}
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

package mcpserver

import (
	"errors"
	"strings"
	"sync"
	"time"
)

type SignalType string

const (
	SignalReadyForReview         SignalType = "ready_for_review"
	SignalBlocked                SignalType = "blocked"
	SignalRequestArchitectReview SignalType = "request_architect_revision"
)

var (
	ErrSessionNotListening    = errors.New("session not listening")
	ErrSignalBufferBacklogged = errors.New("session signal buffer full")
)

type Signal struct {
	Type      SignalType `json:"type"`
	SessionID string     `json:"session_id"`
	Summary   string     `json:"summary,omitempty"`
	Reason    string     `json:"reason,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type SignalBus struct {
	mu      sync.RWMutex
	buffer  int
	waiters map[string]chan Signal
}

func NewSignalBus(buffer int) *SignalBus {
	if buffer <= 0 {
		buffer = 8
	}
	return &SignalBus{
		buffer:  buffer,
		waiters: make(map[string]chan Signal),
	}
}

func (b *SignalBus) Register(sessionID string) <-chan Signal {
	if b == nil {
		return nil
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	if existing, ok := b.waiters[sessionID]; ok {
		return existing
	}

	ch := make(chan Signal, b.buffer)
	b.waiters[sessionID] = ch
	return ch
}

func (b *SignalBus) Release(sessionID string) {
	if b == nil {
		return
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return
	}

	b.mu.Lock()
	ch, ok := b.waiters[sessionID]
	if ok {
		delete(b.waiters, sessionID)
	}
	b.mu.Unlock()

	if ok {
		close(ch)
	}
}

func (b *SignalBus) Publish(sig Signal) error {
	if b == nil {
		return ErrSessionNotListening
	}

	sig.SessionID = strings.TrimSpace(sig.SessionID)
	sig.Summary = strings.TrimSpace(sig.Summary)
	sig.Reason = strings.TrimSpace(sig.Reason)
	if sig.CreatedAt.IsZero() {
		sig.CreatedAt = time.Now().UTC()
	}

	b.mu.RLock()
	ch, ok := b.waiters[sig.SessionID]
	b.mu.RUnlock()
	if !ok || ch == nil {
		return ErrSessionNotListening
	}

	select {
	case ch <- sig:
		return nil
	default:
		return ErrSignalBufferBacklogged
	}
}

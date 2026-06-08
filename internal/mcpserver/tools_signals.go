package mcpserver

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type SignalHandlers struct {
	logger   *slog.Logger
	research engineerSessionContextLoader
	signals  *SignalBus
}

func NewSignalHandlers(logger *slog.Logger, loader engineerSessionContextLoader, bus *SignalBus) *SignalHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &SignalHandlers{
		logger:   logger,
		research: loader,
		signals:  bus,
	}
}

func (h *SignalHandlers) RegisterOn(s *Server) {
	if h == nil || s == nil {
		return
	}

	writeOpts := ToolOptions{
		ReadOnly:    false,
		Idempotent:  false,
		Destructive: false,
		OpenWorld:   false,
	}

	s.AddToolWithOptions("autolab_declare_ready_for_review", "Signal that the current workspace iteration is ready for review.", map[string]any{
		"type":     "object",
		"required": []string{"summary"},
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
		},
	}, writeOpts, h.DeclareReadyForReview)

	s.AddToolWithOptions("autolab_declare_blocked", "Signal that the current workspace iteration is blocked and needs help.", map[string]any{
		"type":     "object",
		"required": []string{"reason"},
		"properties": map[string]any{
			"reason": map[string]any{"type": "string"},
		},
	}, writeOpts, h.DeclareBlocked)

	s.AddToolWithOptions("autolab_request_architect_revision", "Signal that the current proposal needs an Architect revision before continuing.", map[string]any{
		"type":     "object",
		"required": []string{"reason"},
		"properties": map[string]any{
			"reason": map[string]any{"type": "string"},
		},
	}, writeOpts, h.RequestArchitectRevision)
}

func (h *SignalHandlers) DeclareReadyForReview(ctx context.Context, args map[string]any) (map[string]any, error) {
	summary := strings.TrimSpace(stringArg(args, "summary"))
	if summary == "" {
		return nil, toolError("summary_required", "summary is required")
	}
	return h.publish(ctx, Signal{
		Type:    SignalReadyForReview,
		Summary: summary,
	})
}

func (h *SignalHandlers) DeclareBlocked(ctx context.Context, args map[string]any) (map[string]any, error) {
	reason := strings.TrimSpace(stringArg(args, "reason"))
	if reason == "" {
		return nil, toolError("reason_required", "reason is required")
	}
	return h.publish(ctx, Signal{
		Type:   SignalBlocked,
		Reason: reason,
	})
}

func (h *SignalHandlers) RequestArchitectRevision(ctx context.Context, args map[string]any) (map[string]any, error) {
	reason := strings.TrimSpace(stringArg(args, "reason"))
	if reason == "" {
		return nil, toolError("reason_required", "reason is required")
	}
	return h.publish(ctx, Signal{
		Type:   SignalRequestArchitectReview,
		Reason: reason,
	})
}

func (h *SignalHandlers) publish(ctx context.Context, sig Signal) (map[string]any, error) {
	if h == nil || h.signals == nil {
		return nil, toolError("signal_bus_unavailable", "signal bus is not configured")
	}

	current, err := currentEngineerSessionContext(ctx, h.research)
	if err != nil {
		return nil, err
	}

	sig.SessionID = current.SessionID
	if err := h.signals.Publish(sig); err != nil {
		switch {
		case errors.Is(err, ErrSessionNotListening):
			return nil, toolError("session_not_listening", "engineer session is not listening for signals")
		case errors.Is(err, ErrSignalBufferBacklogged):
			return nil, toolError("signal_backpressure", "engineer session signal buffer is full")
		default:
			return nil, toolError("signal_publish_failed", err.Error())
		}
	}

	if h.logger != nil {
		h.logger.Debug("published engineer signal",
			"session_id", current.SessionID,
			"experiment_id", current.ExperimentID,
			"thread_id", current.ThreadID,
			"signal", string(sig.Type),
		)
	}

	return map[string]any{
		"accepted":      true,
		"session_id":    current.SessionID,
		"experiment_id": current.ExperimentID,
		"thread_id":     current.ThreadID,
		"signal":        string(sig.Type),
	}, nil
}

var _ engineerSessionContextLoader = (*research.Store)(nil)

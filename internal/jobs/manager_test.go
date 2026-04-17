package jobs

import (
	"context"
	"errors"
	"testing"
)

func TestShouldRequeueOnShutdown(t *testing.T) {
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want bool
	}{
		{
			name: "requeues when shutdown cancels handler",
			ctx:  cancelledCtx,
			err:  context.Canceled,
			want: true,
		},
		{
			name: "requeues when shutdown hits deadline",
			ctx:  cancelledCtx,
			err:  context.DeadlineExceeded,
			want: true,
		},
		{
			name: "does not requeue unrelated errors",
			ctx:  cancelledCtx,
			err:  errors.New("boom"),
			want: false,
		},
		{
			name: "does not requeue when context is still active",
			ctx:  context.Background(),
			err:  context.Canceled,
			want: false,
		},
		{
			name: "does not requeue nil error",
			ctx:  cancelledCtx,
			err:  nil,
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRequeueOnShutdown(tc.ctx, tc.err); got != tc.want {
				t.Fatalf("shouldRequeueOnShutdown() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClassifyWorkflowFailure(t *testing.T) {
	tests := []struct {
		name                  string
		workflowKind          string
		err                   error
		wantFailureClass      string
		wantFailureStage      string
		wantRetryable         bool
		wantRecommendedAction string
	}{
		{
			name:                  "marks missing handlers as dispatch configuration issues",
			workflowKind:          "architect_thread_plan",
			err:                   errors.New("no registered job handler"),
			wantFailureClass:      "configuration",
			wantFailureStage:      "dispatch",
			wantRetryable:         false,
			wantRecommendedAction: "register_handler_or_disable_workflow",
		},
		{
			name:                  "maps review timeouts to retryable review failures",
			workflowKind:          "review",
			err:                   errors.New("provider request timed out"),
			wantFailureClass:      "timeout",
			wantFailureStage:      "review",
			wantRetryable:         true,
			wantRecommendedAction: "inspect_logs_and_retry",
		},
		{
			name:                  "maps invalid payloads to non retryable input failures",
			workflowKind:          "scout",
			err:                   errors.New("decode payload: invalid character"),
			wantFailureClass:      "input",
			wantFailureStage:      "discovery",
			wantRetryable:         false,
			wantRecommendedAction: "fix_input_and_retry",
		},
		{
			name:                  "maps resource failures for taste workflows",
			workflowKind:          "taste_compare",
			err:                   errors.New("worker hit OOM during comparison"),
			wantFailureClass:      "resource",
			wantFailureStage:      "taste",
			wantRetryable:         true,
			wantRecommendedAction: "increase_budget_or_memory",
		},
		{
			name:                  "falls back to execution classification",
			workflowKind:          "manifest_refresh",
			err:                   errors.New("unexpected downstream failure"),
			wantFailureClass:      "execution",
			wantFailureStage:      "manifest",
			wantRetryable:         true,
			wantRecommendedAction: "inspect_logs",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			failureClass, failureStage, retryable, recommendedAction := classifyWorkflowFailure(tc.workflowKind, tc.err)
			if failureClass != tc.wantFailureClass {
				t.Fatalf("failureClass = %q, want %q", failureClass, tc.wantFailureClass)
			}
			if failureStage != tc.wantFailureStage {
				t.Fatalf("failureStage = %q, want %q", failureStage, tc.wantFailureStage)
			}
			if retryable != tc.wantRetryable {
				t.Fatalf("retryable = %v, want %v", retryable, tc.wantRetryable)
			}
			if recommendedAction != tc.wantRecommendedAction {
				t.Fatalf("recommendedAction = %q, want %q", recommendedAction, tc.wantRecommendedAction)
			}
		})
	}
}

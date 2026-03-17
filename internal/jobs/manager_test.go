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

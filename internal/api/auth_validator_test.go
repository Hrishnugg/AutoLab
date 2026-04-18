package api

import (
	"context"
	"testing"
)

// TestValidateOperatorTokenEnvFallback exercises the env-fallback branch
// without a DB. DB-backed tokens are exercised end-to-end via the live
// smoke in the operator-tokens PR description (requires a seeded pool).
func TestValidateOperatorTokenEnvFallback(t *testing.T) {
	h := &Handler{} // no DB, no research store — exercises env path only

	cases := []struct {
		name      string
		presented string
		envToken  string
		wantName  string
		wantOK    bool
	}{
		{"empty header rejected", "", "real-token", "", false},
		{"empty env rejected", "real-token", "", "", false},
		{"wrong token rejected", "wrong", "real-token", "", false},
		{"exact match accepted", "real-token", "real-token", "env", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, ok := h.ValidateOperatorToken(context.Background(), tc.presented, tc.envToken)
			if ok != tc.wantOK {
				t.Errorf("ok = %v, want %v", ok, tc.wantOK)
			}
			if name != tc.wantName {
				t.Errorf("name = %q, want %q", name, tc.wantName)
			}
		})
	}
}

// TestOperatorNameFromContext verifies the context accessor survives a
// pass through WithOperatorName and defaults to "" otherwise.
func TestOperatorNameFromContext(t *testing.T) {
	if got := OperatorNameFromContext(context.Background()); got != "" {
		t.Errorf("empty context returned %q, want \"\"", got)
	}
	ctx := WithOperatorName(context.Background(), "Hrishi")
	if got := OperatorNameFromContext(ctx); got != "Hrishi" {
		t.Errorf("ctx name = %q, want \"Hrishi\"", got)
	}
}

package research

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// TestGenerateOperatorTokenShape verifies the raw-token format (`op_` +
// 24-hex chars) — this is locked because it bleeds into operator UIs and
// docs. If the shape ever needs to change, update this test and the
// format comment in operator_tokens.go together.
func TestGenerateOperatorTokenShape(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 8; i++ {
		raw, err := generateOperatorToken()
		if err != nil {
			t.Fatalf("generateOperatorToken: %v", err)
		}
		if !strings.HasPrefix(raw, "op_") {
			t.Errorf("token missing op_ prefix: %q", raw)
		}
		if len(raw) != 3+2*operatorTokenRandomBytes {
			t.Errorf("token length = %d, want %d", len(raw), 3+2*operatorTokenRandomBytes)
		}
		if seen[raw] {
			t.Errorf("duplicate token generated: %q", raw)
		}
		seen[raw] = true
	}
}

// TestHashOperatorTokenRoundtrip verifies that hashing is deterministic
// (same input -> same output) and that distinct inputs diverge.
func TestHashOperatorTokenRoundtrip(t *testing.T) {
	a := "op_a1b2c3d4e5f67890abcdef12"
	b := "op_a1b2c3d4e5f67890abcdef13"

	if hashOperatorToken(a) != hashOperatorToken(a) {
		t.Error("hash is non-deterministic")
	}
	if hashOperatorToken(a) == hashOperatorToken(b) {
		t.Error("hashes collide on distinct inputs")
	}
	if len(hashOperatorToken(a)) != 64 {
		t.Errorf("hash length = %d, want 64 (sha256 hex)", len(hashOperatorToken(a)))
	}
}

// TestOperatorTokenShape locks the JSON contract that the /admin/tokens
// endpoint (and the frontend schema) depend on. Field rename or tag
// removal breaks this before it breaks the operator UI.
func TestOperatorTokenShape(t *testing.T) {
	revoked := time.Date(2026, 4, 17, 10, 0, 0, 0, time.UTC)
	lastUsed := time.Date(2026, 4, 17, 9, 0, 0, 0, time.UTC)
	sample := OperatorToken{
		ID:           "tok_1",
		OperatorName: "Hrishi",
		TokenPrefix:  "op_a1b2c",
		CreatedAt:    time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC),
		RevokedAt:    &revoked,
		LastUsedAt:   &lastUsed,
	}
	raw, err := json.Marshal(sample)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(raw)
	for _, key := range []string{
		`"id"`,
		`"operator_name"`,
		`"token_prefix"`,
		`"created_at"`,
		`"revoked_at"`,
		`"last_used_at"`,
	} {
		if !strings.Contains(s, key) {
			t.Errorf("OperatorToken JSON missing %s: %s", key, s)
		}
	}
}

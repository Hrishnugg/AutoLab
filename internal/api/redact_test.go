package api

import "testing"

func TestRedactSecretsLeavesBenignTextAlone(t *testing.T) {
	in := "TypeError: Cannot read properties of undefined at useQuery"
	if got := redactSecrets(in); got != in {
		t.Fatalf("redactSecrets should leave benign text unchanged, got %q", got)
	}
}

func TestRedactSecretsRedactsCredentialPatterns(t *testing.T) {
	cases := []struct {
		name string
		in   string
		// We assert that the output contains [REDACTED] and does NOT contain
		// the secret fragment — not an exact match, since some patterns
		// retain the key name.
		secret string
	}{
		{"token query param", "POST /api/v1/admin/scout/run?token=abc123xyz789", "abc123xyz789"},
		{"api_key in stack", "Error: api_key=sk-proj-0ab3f9cc failed validation", "sk-proj-0ab3f9cc"},
		{"bearer header", "Request failed: Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig", "eyJhbGciOiJIUzI1NiJ9"},
		{"password assignment", `ConfigError password="hunter2supersecret"`, "hunter2supersecret"},
		{"dev operator token", "401 on /admin/council/run (header=dev-operator-token-abc12345def)", "dev-operator-token-abc12345def"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := redactSecrets(tc.in)
			if got == tc.in {
				t.Fatalf("expected redaction for %q, got unchanged output", tc.in)
			}
			if contains(got, tc.secret) {
				t.Fatalf("expected secret %q to be stripped, got %q", tc.secret, got)
			}
			if !contains(got, "[REDACTED]") {
				t.Fatalf("expected [REDACTED] marker, got %q", got)
			}
		})
	}
}

func TestRedactSecretsEmpty(t *testing.T) {
	if got := redactSecrets(""); got != "" {
		t.Fatalf("redactSecrets(\"\") should return empty, got %q", got)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

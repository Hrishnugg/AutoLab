package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/api"
)

func TestNewRouterWithOptionsMountsMCPHandler(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{
		MCPHandler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
		MCPMountPath: "/custom/mcp",
	})

	req := httptest.NewRequest(http.MethodPost, "/custom/mcp", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", recorder.Code)
	}
}

func TestNewRouterRegistersEngineerReadRoutes(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{})
	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "sessions index", path: "/api/v1/engineer-sessions"},
		{name: "session detail", path: "/api/v1/engineer-sessions/00000000-0000-0000-0000-000000000002"},
		{name: "session by experiment", path: "/api/v1/experiments/00000000-0000-0000-0000-000000000001/engineer-session"},
		{name: "iterations by session", path: "/api/v1/engineer-sessions/00000000-0000-0000-0000-000000000002/iterations"},
		{name: "tool calls by iteration", path: "/api/v1/engineer-iterations/00000000-0000-0000-0000-000000000003/tool-calls"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			if recorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("expected route to match DB-gated handler with 503, got %d", recorder.Code)
			}
		})
	}
}

func TestAdminRoutesFailClosedWithoutAuthPath(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scout/run", strings.NewReader(`{}`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := responseCode(t, recorder); got != "admin_token_not_configured" {
		t.Fatalf("expected admin_token_not_configured, got %q", got)
	}
}

func TestAdminRoutesRequireValidOperatorToken(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{AdminToken: "secret-token"})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scout/run", strings.NewReader(`{}`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := responseCode(t, recorder); got != "invalid_admin_token" {
		t.Fatalf("expected invalid_admin_token, got %q", got)
	}
}

func TestAdminRoutesAcceptEnvOperatorToken(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{AdminToken: "secret-token"})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/scout/run", strings.NewReader(`{}`))
	req.Header.Set("X-Operator-Token", "secret-token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code == http.StatusUnauthorized || recorder.Code == http.StatusServiceUnavailable {
		t.Fatalf("expected request to pass auth middleware, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := responseCode(t, recorder); got == "invalid_admin_token" || got == "admin_token_not_configured" {
		t.Fatalf("expected downstream handler response, got auth code %q", got)
	}
}

func TestAdminDiagnosticRoutesRequireOperatorToken(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{AdminToken: "secret-token"})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/metrics", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if got := responseCode(t, recorder); got != "invalid_admin_token" {
		t.Fatalf("expected invalid_admin_token, got %q", got)
	}
}

func TestAdminDiagnosticRoutesAcceptOperatorToken(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{AdminToken: "secret-token"})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/live-stats", nil)
	req.Header.Set("X-Operator-Token", "secret-token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code == http.StatusUnauthorized || (recorder.Code == http.StatusServiceUnavailable && responseCode(t, recorder) == "admin_token_not_configured") {
		t.Fatalf("expected request to pass auth middleware, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestCORSAllowsOperatorTokenHeader(t *testing.T) {
	router := NewRouterWithOptions(&api.Handler{}, RouterOptions{AdminToken: "secret-token"})

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/admin/scout/run", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "X-Operator-Token")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected CORS preflight 200, got %d", recorder.Code)
	}
	if allowed := recorder.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(strings.ToLower(allowed), "x-operator-token") {
		t.Fatalf("expected CORS to allow X-Operator-Token, got %q", allowed)
	}
}

func TestNormalizeMountPathUsesDefault(t *testing.T) {
	if got := normalizeMountPath(""); got != "/api/v1/mcp/engineer" {
		t.Fatalf("unexpected default mount path: %q", got)
	}
	if got := normalizeMountPath("custom/mcp"); got != "/custom/mcp" {
		t.Fatalf("unexpected normalized path: %q", got)
	}
}

func responseCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response body %q: %v", recorder.Body.String(), err)
	}
	return body.Code
}

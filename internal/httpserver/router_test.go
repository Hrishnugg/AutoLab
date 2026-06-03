package httpserver

import (
	"net/http"
	"net/http/httptest"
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

func TestNormalizeMountPathUsesDefault(t *testing.T) {
	if got := normalizeMountPath(""); got != "/api/v1/mcp/engineer" {
		t.Fatalf("unexpected default mount path: %q", got)
	}
	if got := normalizeMountPath("custom/mcp"); got != "/custom/mcp" {
		t.Fatalf("unexpected normalized path: %q", got)
	}
}

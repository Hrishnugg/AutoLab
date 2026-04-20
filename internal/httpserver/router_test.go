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

func TestNormalizeMountPathUsesDefault(t *testing.T) {
	if got := normalizeMountPath(""); got != "/api/v1/mcp/engineer" {
		t.Fatalf("unexpected default mount path: %q", got)
	}
	if got := normalizeMountPath("custom/mcp"); got != "/custom/mcp" {
		t.Fatalf("unexpected normalized path: %q", got)
	}
}

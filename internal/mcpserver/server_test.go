package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMountReturnsHandler(t *testing.T) {
	srv := New(nil, Options{})
	srv.AddTool("ping", "return pong", nil, func(ctx context.Context, args map[string]any) (map[string]any, error) {
		return map[string]any{"pong": true}, nil
	})
	ts := httptest.NewServer(srv.HTTPHandler())
	defer ts.Close()

	body := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		t.Fatalf("unexpected status %s", resp.Status)
	}
}

func TestSessionFromRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer session:session-123:opaque-token")

	sc := sessionFromRequest(req)
	if sc.Token != "session:session-123:opaque-token" || sc.SessionID != "session-123" {
		t.Fatalf("unexpected session context: %+v", sc)
	}

	req = httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer session:missing-opaque")
	sc = sessionFromRequest(req)
	if sc.Token == "" || sc.SessionID != "" {
		t.Fatalf("expected malformed token with empty session id, got %+v", sc)
	}
}

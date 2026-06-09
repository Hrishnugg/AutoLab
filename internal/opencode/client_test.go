package opencode

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientCreateSessionPromptAbort(t *testing.T) {
	workspaceDir := t.TempDir()
	normalizedDir := normalizeDirectory(workspaceDir)
	var sawCreate, sawPrompt, sawAbort bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "autolab" || pass != "pw" {
			t.Fatalf("expected basic auth on request to %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			sawCreate = true
			if r.URL.Query().Get("directory") != normalizedDir {
				t.Fatalf("unexpected create session directory query: %s", r.URL.RawQuery)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create session body: %v", err)
			}
			if _, exists := body["parentID"]; exists {
				t.Fatalf("expected parentID to be omitted when empty, got %+v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":        "ses-1",
				"directory": normalizedDir,
				"projectID": "proj-1",
				"title":     "Workspace",
				"version":   "v1.4.11",
				"time": map[string]any{
					"created": 1,
					"updated": 1,
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/session/ses-1/message":
			sawPrompt = true
			if r.URL.Query().Get("directory") != normalizedDir {
				t.Fatalf("unexpected prompt directory query: %s", r.URL.RawQuery)
			}
			body := struct {
				Agent string `json:"agent"`
			}{}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode prompt body: %v", err)
			}
			if body.Agent != "build" {
				t.Fatalf("expected prompt agent build, got %q", body.Agent)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"info": map[string]any{
					"id":         "msg-1",
					"cost":       0.01,
					"mode":       "build",
					"modelID":    "claude-sonnet-4-6",
					"parentID":   "msg-0",
					"path":       map[string]any{"cwd": "/tmp/workspace", "root": "/tmp/workspace"},
					"providerID": "anthropic",
					"role":       "assistant",
					"sessionID":  "ses-1",
					"system":     []string{},
					"time":       map[string]any{"created": 1, "completed": 2},
					"tokens": map[string]any{
						"cache":     map[string]any{"read": 0, "write": 0},
						"input":     10,
						"output":    20,
						"reasoning": 0,
					},
				},
				"parts": []any{},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/session/ses-1/abort":
			sawAbort = true
			_ = json.NewEncoder(w).Encode(true)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(ClientConfig{
		BaseURL:  server.URL,
		Username: "autolab",
		Password: "pw",
	})

	session, err := client.CreateSession(context.Background(), CreateSessionInput{
		Directory: workspaceDir,
		Title:     "Workspace",
	})
	if err != nil {
		t.Fatalf("CreateSession returned error: %v", err)
	}
	if session.ID != "ses-1" || session.Directory != normalizedDir {
		t.Fatalf("unexpected session response: %+v", session)
	}

	if err := client.Prompt(context.Background(), "ses-1", PromptInput{
		Directory: workspaceDir,
		Agent:     "build",
		Tools:     map[string]bool{"bash": true},
		Text:      "hello world",
	}); err != nil {
		t.Fatalf("Prompt returned error: %v", err)
	}
	if err := client.Abort(context.Background(), "ses-1", workspaceDir); err != nil {
		t.Fatalf("Abort returned error: %v", err)
	}

	if !sawCreate || !sawPrompt || !sawAbort {
		t.Fatalf("expected create/prompt/abort calls, got create=%v prompt=%v abort=%v", sawCreate, sawPrompt, sawAbort)
	}
}

func TestClientSubscribeParsesEvents(t *testing.T) {
	workspaceDir := t.TempDir()
	normalizedDir := normalizeDirectory(workspaceDir)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/event" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("directory") != normalizedDir {
			t.Fatalf("unexpected event query: %s", r.URL.RawQuery)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("expected event response writer to support flushing")
		}

		_, _ = w.Write([]byte("data: {\"type\":\"server.connected\",\"properties\":{}}\n\n"))
		flusher.Flush()
		_, _ = w.Write([]byte("data: {\"type\":\"message.updated\",\"properties\":{\"info\":{\"id\":\"m1\",\"role\":\"assistant\",\"sessionID\":\"ses-1\",\"providerID\":\"anthropic\",\"modelID\":\"claude\",\"tokens\":{\"input\":10,\"output\":20},\"cost\":0.01,\"time\":{\"created\":1,\"completed\":2}}}}\n\n"))
		flusher.Flush()
	}))
	defer server.Close()

	client := NewClient(ClientConfig{BaseURL: server.URL})
	stream, err := client.Subscribe(context.Background(), workspaceDir)
	if err != nil {
		t.Fatalf("Subscribe returned error: %v", err)
	}
	defer stream.Close()

	if !stream.Next() {
		t.Fatalf("expected first event, got err=%v", stream.Err())
	}
	first := stream.Current()
	if first.Type != "server.connected" {
		t.Fatalf("unexpected first event: %+v", first)
	}

	if !stream.Next() {
		t.Fatalf("expected second event, got err=%v", stream.Err())
	}
	second := stream.Current()
	if second.Type != "message.updated" {
		t.Fatalf("unexpected second event type: %+v", second)
	}
	if !strings.Contains(string(second.Properties), "\"providerID\":\"anthropic\"") {
		t.Fatalf("unexpected second event properties: %s", string(second.Properties))
	}
}

func TestNormalizeDirectoryResolvesExistingPath(t *testing.T) {
	dir := t.TempDir()
	want, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("abs tempdir: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(want); err == nil && resolved != "" {
		want = resolved
	}

	got := normalizeDirectory(dir)
	if got != want {
		t.Fatalf("normalizeDirectory(%q) = %q, want %q", dir, got, want)
	}
}

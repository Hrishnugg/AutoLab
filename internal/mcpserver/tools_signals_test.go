package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
	"github.com/Hrishnugg/AutoLab/internal/testdb"
)

func TestSignalBusPublishAndRelease(t *testing.T) {
	bus := NewSignalBus(1)
	ch := bus.Register("sess-1")
	if ch == nil {
		t.Fatal("expected signal channel")
	}

	if err := bus.Publish(Signal{Type: SignalReadyForReview, SessionID: "sess-1", Summary: "done"}); err != nil {
		t.Fatalf("publish signal: %v", err)
	}

	got := <-ch
	if got.Type != SignalReadyForReview || got.SessionID != "sess-1" || got.Summary != "done" {
		t.Fatalf("unexpected published signal: %+v", got)
	}

	bus.Release("sess-1")
	if err := bus.Publish(Signal{Type: SignalBlocked, SessionID: "sess-1", Reason: "stuck"}); err == nil {
		t.Fatal("expected publish after release to fail")
	}
}

func TestSignalHandlersPublishSignals(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}

	bus := NewSignalBus(4)
	ch := bus.Register(session.ID)
	handlers := NewSignalHandlers(nil, db.Store, bus)
	sessionCtx := WithSession(ctx, SessionContext{
		SessionID: session.ID,
		Token:     "session:" + session.ID + ":opaque",
	})

	res, err := handlers.DeclareReadyForReview(sessionCtx, map[string]any{"summary": "done"})
	if err != nil {
		t.Fatalf("DeclareReadyForReview returned error: %v", err)
	}
	if accepted, _ := res["accepted"].(bool); !accepted {
		t.Fatalf("expected accepted result, got %+v", res)
	}
	sig := <-ch
	if sig.Type != SignalReadyForReview || sig.Summary != "done" || sig.SessionID != session.ID {
		t.Fatalf("unexpected ready signal: %+v", sig)
	}

	if _, err := handlers.DeclareBlocked(sessionCtx, map[string]any{"reason": "need dependency"}); err != nil {
		t.Fatalf("DeclareBlocked returned error: %v", err)
	}
	sig = <-ch
	if sig.Type != SignalBlocked || sig.Reason != "need dependency" {
		t.Fatalf("unexpected blocked signal: %+v", sig)
	}

	if _, err := handlers.RequestArchitectRevision(sessionCtx, map[string]any{"reason": "proposal drift"}); err != nil {
		t.Fatalf("RequestArchitectRevision returned error: %v", err)
	}
	sig = <-ch
	if sig.Type != SignalRequestArchitectReview || sig.Reason != "proposal drift" {
		t.Fatalf("unexpected architect revision signal: %+v", sig)
	}
}

func TestSignalHandlersRequireListeningSession(t *testing.T) {
	ctx := context.Background()
	db := testdb.New(t)
	experiment := testdb.SeedExperiment(t, ctx, db.Store)
	session, err := db.Store.CreateEngineerSession(ctx, research.CreateEngineerSessionParams{
		ExperimentID:    experiment.ID,
		OpencodeVersion: "v1.4.11",
	})
	if err != nil {
		t.Fatalf("create engineer session: %v", err)
	}

	handlers := NewSignalHandlers(nil, db.Store, NewSignalBus(1))
	sessionCtx := WithSession(ctx, SessionContext{
		SessionID: session.ID,
		Token:     "session:" + session.ID + ":opaque",
	})

	_, err = handlers.DeclareReadyForReview(sessionCtx, map[string]any{"summary": "done"})
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "session_not_listening" {
		t.Fatalf("expected session_not_listening error, got %#v", err)
	}
}

func TestSignalHandlersValidateArgsAndSession(t *testing.T) {
	handlers := NewSignalHandlers(nil, &research.Store{}, NewSignalBus(1))

	if _, err := handlers.DeclareReadyForReview(context.Background(), map[string]any{"summary": "done"}); err == nil {
		t.Fatal("expected missing session token error")
	}

	ctx := WithSession(context.Background(), SessionContext{
		SessionID: "missing",
		Token:     "session:missing:opaque",
	})
	if _, err := handlers.DeclareBlocked(ctx, map[string]any{"reason": "need help"}); err == nil {
		t.Fatal("expected unresolved session error")
	}

	if _, err := handlers.DeclareReadyForReview(ctx, map[string]any{"summary": ""}); err == nil {
		t.Fatal("expected summary_required error")
	}
	if _, err := handlers.RequestArchitectRevision(ctx, map[string]any{"reason": ""}); err == nil {
		t.Fatal("expected reason_required error")
	}
}

func TestSignalToolsListedOverHTTP(t *testing.T) {
	srv := New(nil, Options{})
	NewSignalHandlers(nil, &research.Store{}, NewSignalBus(1)).RegisterOn(srv)

	ts := httptest.NewServer(srv.HTTPHandler())
	defer ts.Close()

	payload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	})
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

	var body struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	got := make(map[string]bool)
	for _, tool := range body.Result.Tools {
		got[tool.Name] = true
	}
	for _, name := range []string{
		"autolab_declare_ready_for_review",
		"autolab_declare_blocked",
		"autolab_request_architect_revision",
	} {
		if !got[name] {
			t.Fatalf("expected tool %q in tools/list, got %+v", name, body.Result.Tools)
		}
	}
}

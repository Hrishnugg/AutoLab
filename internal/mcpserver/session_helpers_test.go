package mcpserver

import (
	"context"
	"testing"

	"github.com/Hrishnugg/AutoLab/internal/research"
)

type fakeSessionLoader struct {
	item research.EngineerSessionContext
}

func (f *fakeSessionLoader) GetEngineerSessionContext(ctx context.Context, sessionID string) (research.EngineerSessionContext, bool, error) {
	return f.item, true, nil
}

func TestCurrentEngineerSessionContextValidatesTokenHash(t *testing.T) {
	token := "session:sess-1:deadbeef"
	loader := &fakeSessionLoader{item: research.EngineerSessionContext{
		SessionID:      "sess-1",
		MCPTokenSHA256: research.HashEngineerMCPToken(token),
	}}

	ctx := WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: token})
	if _, err := currentEngineerSessionContext(ctx, loader); err != nil {
		t.Fatalf("expected matching token to be accepted, got %v", err)
	}

	ctx = WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: "session:sess-1:wrongsuffix"})
	_, err := currentEngineerSessionContext(ctx, loader)
	typed, ok := err.(*ToolCallError)
	if !ok || typed.Code != "invalid_session_token" {
		t.Fatalf("expected invalid_session_token for wrong suffix, got %#v", err)
	}
}

func TestCurrentEngineerSessionContextAllowsLegacySessionsWithoutHash(t *testing.T) {
	loader := &fakeSessionLoader{item: research.EngineerSessionContext{SessionID: "sess-1"}}
	ctx := WithSession(context.Background(), SessionContext{SessionID: "sess-1", Token: "session:sess-1:anything"})
	if _, err := currentEngineerSessionContext(ctx, loader); err != nil {
		t.Fatalf("expected legacy session (no stored hash) to be accepted, got %v", err)
	}
}

package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Hrishnugg/AutoLab/internal/live"
)

func TestLiveWebSocketRejectsForbiddenOrigin(t *testing.T) {
	handler := &Handler{live: live.NewBroker()}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/ws", nil)
	request.Header.Set("Origin", "https://example.com")
	recorder := httptest.NewRecorder()

	handler.LiveWebSocket(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
	}
}

func TestLiveWebSocketSendsHelloAndFiltersUpdates(t *testing.T) {
	broker := live.NewBroker()
	server := httptest.NewServer(http.HandlerFunc((&Handler{live: broker}).LiveWebSocket))
	defer server.Close()

	conn := dialLiveSocket(t, server.URL)
	defer conn.Close()

	var hello live.HelloMessage
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("read hello: %v", err)
	}
	if hello.Type != "hello" {
		t.Fatalf("expected hello message, got %#v", hello)
	}
	if len(hello.Topics) == 0 {
		t.Fatal("expected supported topics in hello message")
	}

	if err := conn.WriteJSON(live.SubscribeMessage{
		Type:   "subscribe",
		Topics: []string{live.TopicJobs},
		Refs:   []live.Ref{{Kind: live.RefJob, ID: "job-1"}},
	}); err != nil {
		t.Fatalf("write subscribe: %v", err)
	}

	time.Sleep(25 * time.Millisecond)
	broker.Publish(live.NewUpdate("job_status_changed", []string{live.TopicJobs}, live.Ref{Kind: live.RefJob, ID: "job-1"}))
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}

	var update live.UpdateEvent
	if err := conn.ReadJSON(&update); err != nil {
		t.Fatalf("read update: %v", err)
	}
	if update.Type != "update" {
		t.Fatalf("expected update message, got %#v", update)
	}
	if update.Reason != "job_status_changed" {
		t.Fatalf("unexpected update reason %q", update.Reason)
	}
}

func TestLiveWebSocketIgnoresUnmatchedUpdates(t *testing.T) {
	broker := live.NewBroker()
	server := httptest.NewServer(http.HandlerFunc((&Handler{live: broker}).LiveWebSocket))
	defer server.Close()

	conn := dialLiveSocket(t, server.URL)
	defer conn.Close()

	var hello live.HelloMessage
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("read hello: %v", err)
	}

	if err := conn.WriteJSON(live.SubscribeMessage{
		Type:   "subscribe",
		Topics: []string{live.TopicJobs},
		Refs:   []live.Ref{{Kind: live.RefJob, ID: "job-1"}},
	}); err != nil {
		t.Fatalf("write subscribe: %v", err)
	}

	time.Sleep(25 * time.Millisecond)
	broker.Publish(live.NewUpdate("artifact_updated", []string{live.TopicArtifacts}, live.Ref{Kind: live.RefArtifact, ID: "artifact-1"}))
	assertNoLiveMessage(t, conn, 150*time.Millisecond)
}

func dialLiveSocket(t *testing.T, serverURL string) *websocket.Conn {
	t.Helper()

	wsURL := "ws" + strings.TrimPrefix(serverURL, "http") + "/api/v1/ws"
	header := http.Header{}
	header.Set("Origin", "http://localhost:5173")
	conn, response, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		if response != nil {
			t.Fatalf("dial websocket: %v (status %s)", err, response.Status)
		}
		t.Fatalf("dial websocket: %v", err)
	}
	return conn
}

func assertNoLiveMessage(t *testing.T, conn *websocket.Conn, timeout time.Duration) {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	_, _, err := conn.ReadMessage()
	if err == nil {
		t.Fatal("expected no websocket message")
	}
	if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
		t.Fatalf("expected timeout while waiting for websocket message, got %v", err)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		t.Fatalf("clear read deadline: %v", err)
	}
}

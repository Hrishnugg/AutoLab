package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/embeddings"
)

func TestGeminiEmbeddingProviderEmbedsBatch(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models/gemini-embeddings-2:batchEmbedContents" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.Header.Get("x-goog-api-key"); got != "test-key" {
			t.Fatalf("unexpected api key header: %q", got)
		}
		if got := r.Header.Get("Content-Type"); !strings.Contains(got, "application/json") {
			t.Fatalf("unexpected content type: %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"embeddings": [
				{"values": [0.1, 0.2, 0.3]},
				{"values": [0.4, 0.5, 0.6]}
			]
		}`))
	}))
	defer server.Close()

	provider := NewGeminiEmbeddingProvider("test-key", server.URL, "gemini-embeddings-2", 3, 5*time.Second, "test-v1")
	result, err := provider.Embed(context.Background(), embeddings.Request{
		Inputs: []embeddings.Input{
			{Text: "paper chunk", Title: "Paper Title", TaskType: embeddings.TaskRetrievalDocument},
			{Text: "query text", TaskType: embeddings.TaskRetrievalQuery},
		},
	})
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	if err := embeddings.ValidateResponse(provider.Identity(), result, 2); err != nil {
		t.Fatalf("ValidateResponse returned error: %v", err)
	}

	requests, ok := captured["requests"].([]any)
	if !ok || len(requests) != 2 {
		t.Fatalf("expected two requests, got %#v", captured["requests"])
	}
	first := requests[0].(map[string]any)
	if first["model"] != "models/gemini-embeddings-2" {
		t.Fatalf("unexpected first request model: %#v", first["model"])
	}
	firstConfig := first["embedContentConfig"].(map[string]any)
	if firstConfig["taskType"] != embeddings.TaskRetrievalDocument {
		t.Fatalf("unexpected first task type: %#v", firstConfig["taskType"])
	}
	if firstConfig["title"] != "Paper Title" {
		t.Fatalf("unexpected title: %#v", firstConfig["title"])
	}
	if firstConfig["outputDimensionality"].(float64) != 3 {
		t.Fatalf("unexpected dimensionality: %#v", firstConfig["outputDimensionality"])
	}
	if firstConfig["autoTruncate"] != true {
		t.Fatalf("expected autoTruncate true, got %#v", firstConfig["autoTruncate"])
	}

	second := requests[1].(map[string]any)
	secondConfig := second["embedContentConfig"].(map[string]any)
	if secondConfig["taskType"] != embeddings.TaskRetrievalQuery {
		t.Fatalf("unexpected second task type: %#v", secondConfig["taskType"])
	}
	if _, ok := secondConfig["title"]; ok {
		t.Fatalf("did not expect title for query request: %#v", secondConfig)
	}
}

func TestGeminiEmbeddingProviderHandlesEmptyInputWithoutRequest(t *testing.T) {
	hit := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		hit = true
	}))
	defer server.Close()

	provider := NewGeminiEmbeddingProvider("test-key", server.URL, "gemini-embeddings-2", 3, 5*time.Second, "test-v1")
	result, err := provider.Embed(context.Background(), embeddings.Request{})
	if err != nil {
		t.Fatalf("Embed returned error: %v", err)
	}
	if hit {
		t.Fatal("did not expect provider to call API for empty input")
	}
	if len(result.Embeddings) != 0 {
		t.Fatalf("expected no embeddings, got %#v", result.Embeddings)
	}
}

func TestGeminiEmbeddingProviderReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad embedding request"}}`))
	}))
	defer server.Close()

	provider := NewGeminiEmbeddingProvider("test-key", server.URL, "gemini-embeddings-2", 3, 5*time.Second, "test-v1")
	_, err := provider.Embed(context.Background(), embeddings.Request{
		Inputs: []embeddings.Input{{Text: "chunk"}},
	})
	if err == nil || !strings.Contains(err.Error(), "bad embedding request") {
		t.Fatalf("expected API error message, got %v", err)
	}
}

func TestGeminiEmbeddingProviderRequiresAPIKey(t *testing.T) {
	provider := NewGeminiEmbeddingProvider("", "http://127.0.0.1:1", "gemini-embeddings-2", 3, 5*time.Second, "test-v1")
	_, err := provider.Embed(context.Background(), embeddings.Request{
		Inputs: []embeddings.Input{{Text: "chunk"}},
	})
	if err == nil || !strings.Contains(err.Error(), "api key") {
		t.Fatalf("expected api key error, got %v", err)
	}
}

package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/embeddings"
)

const (
	defaultGeminiEmbeddingBaseURL = "https://generativelanguage.googleapis.com/v1beta"
	defaultGeminiEmbeddingModel   = "gemini-embeddings-2"
	defaultEmbeddingVersion       = "text-chunk-v1"
)

type GeminiEmbeddingProvider struct {
	apiKey        string
	baseURL       string
	model         string
	modelResource string
	identity      embeddings.Identity
	httpClient    *http.Client
}

func NewGeminiEmbeddingProvider(apiKey, baseURL, model string, dimensions int, timeout time.Duration, version string) *GeminiEmbeddingProvider {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultGeminiEmbeddingBaseURL
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultGeminiEmbeddingModel
	}
	if dimensions <= 0 {
		dimensions = embeddings.DefaultDimensions
	}
	version = strings.TrimSpace(version)
	if version == "" {
		version = defaultEmbeddingVersion
	}

	return &GeminiEmbeddingProvider{
		apiKey:        strings.TrimSpace(apiKey),
		baseURL:       strings.TrimRight(baseURL, "/"),
		model:         model,
		modelResource: geminiEmbeddingModelResource(model),
		identity: embeddings.Identity{
			Provider:   "gemini",
			Model:      model,
			Dimensions: dimensions,
			Version:    version,
		},
		httpClient: newProviderHTTPClient(timeout),
	}
}

func (p *GeminiEmbeddingProvider) Identity() embeddings.Identity {
	return p.identity
}

func (p *GeminiEmbeddingProvider) Embed(ctx context.Context, req embeddings.Request) (embeddings.Response, error) {
	if strings.TrimSpace(p.apiKey) == "" {
		return embeddings.Response{}, fmt.Errorf("gemini api key not configured")
	}
	if len(req.Inputs) == 0 {
		return embeddings.Response{Embeddings: nil}, nil
	}
	if err := p.identity.Validate(); err != nil {
		return embeddings.Response{}, err
	}

	requests := make([]geminiEmbedContentRequest, 0, len(req.Inputs))
	for idx, input := range req.Inputs {
		text := strings.ToValidUTF8(strings.TrimSpace(input.Text), "")
		if text == "" {
			return embeddings.Response{}, fmt.Errorf("embedding input %d text is required", idx)
		}
		taskType := strings.TrimSpace(input.TaskType)
		if taskType == "" {
			taskType = embeddings.TaskRetrievalDocument
		}
		config := geminiEmbedContentConfig{
			TaskType:             taskType,
			AutoTruncate:         true,
			OutputDimensionality: p.identity.Dimensions,
		}
		if title := strings.TrimSpace(input.Title); title != "" {
			config.Title = title
		}
		requests = append(requests, geminiEmbedContentRequest{
			Model: p.modelResource,
			Content: geminiEmbeddingContent{
				Parts: []geminiEmbeddingPart{{Text: text}},
			},
			Config: config,
		})
	}

	requestBytes, err := json.Marshal(geminiBatchEmbedRequest{Requests: requests})
	if err != nil {
		return embeddings.Response{}, fmt.Errorf("marshal gemini embeddings request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/%s:batchEmbedContents", p.baseURL, p.modelResource)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBytes))
	if err != nil {
		return embeddings.Response{}, fmt.Errorf("build gemini embeddings request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", p.apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return embeddings.Response{}, fmt.Errorf("gemini embeddings request failed: %w", err)
	}
	defer resp.Body.Close()

	responseBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return embeddings.Response{}, fmt.Errorf("read gemini embeddings response: %w", err)
	}
	if resp.StatusCode >= 300 {
		var payload map[string]any
		if len(responseBytes) > 0 {
			_ = json.Unmarshal(responseBytes, &payload)
		}
		return embeddings.Response{}, fmt.Errorf("gemini embeddings api error: %s", extractAPIError(payload, resp.Status))
	}

	var payload geminiBatchEmbedResponse
	if err := json.Unmarshal(responseBytes, &payload); err != nil {
		return embeddings.Response{}, fmt.Errorf("decode gemini embeddings response: %w", err)
	}
	out := make([][]float32, 0, len(payload.Embeddings))
	for _, item := range payload.Embeddings {
		out = append(out, item.Values)
	}
	return embeddings.Response{Embeddings: out}, nil
}

func geminiEmbeddingModelResource(model string) string {
	model = strings.Trim(strings.TrimSpace(model), "/")
	if model == "" {
		model = defaultGeminiEmbeddingModel
	}
	if strings.HasPrefix(model, "models/") {
		return model
	}
	return "models/" + model
}

type geminiBatchEmbedRequest struct {
	Requests []geminiEmbedContentRequest `json:"requests"`
}

type geminiEmbedContentRequest struct {
	Model   string                   `json:"model"`
	Content geminiEmbeddingContent   `json:"content"`
	Config  geminiEmbedContentConfig `json:"embedContentConfig"`
}

type geminiEmbeddingContent struct {
	Parts []geminiEmbeddingPart `json:"parts"`
}

type geminiEmbeddingPart struct {
	Text string `json:"text"`
}

type geminiEmbedContentConfig struct {
	TaskType             string `json:"taskType,omitempty"`
	Title                string `json:"title,omitempty"`
	AutoTruncate         bool   `json:"autoTruncate"`
	OutputDimensionality int    `json:"outputDimensionality,omitempty"`
}

type geminiBatchEmbedResponse struct {
	Embeddings []geminiContentEmbedding `json:"embeddings"`
}

type geminiContentEmbedding struct {
	Values []float32 `json:"values"`
}

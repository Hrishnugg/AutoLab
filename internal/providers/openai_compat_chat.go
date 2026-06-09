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
)

func runOpenAICompatStructuredChat(ctx context.Context, provider *OpenAIAnalysisProvider, instructions, userText string, output any) (*AnalysisCall, error) {
	if strings.TrimSpace(provider.apiKey) == "" {
		return nil, fmt.Errorf("%s api key not configured", provider.name)
	}

	body := map[string]any{
		"model": provider.model,
		"messages": []map[string]any{
			{
				"role":    "system",
				"content": instructions + " Return a single JSON object and no surrounding prose.",
			},
			{
				"role":    "user",
				"content": userText,
			},
		},
		// DeepSeek and Kimi/Moonshot both support OpenAI-style JSON mode; this
		// makes structured output a server-side guarantee instead of relying
		// on the prose instruction alone. extractJSONObjectString remains as a
		// defensive fallback for models that still wrap the object.
		"response_format": map[string]any{"type": "json_object"},
		"stream":          false,
	}

	requestBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal compatibility chat request: %w", err)
	}

	started := time.Now()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.baseURL+"/chat/completions", bytes.NewReader(requestBytes))
	if err != nil {
		return nil, fmt.Errorf("build compatibility chat request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+provider.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := provider.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	responseBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read compatibility chat response: %w", err)
	}

	call := &AnalysisCall{
		ModelProvider: provider.name,
		ModelName:     provider.model,
		LatencyMs:     int(time.Since(started).Milliseconds()),
		RequestPayload: map[string]any{
			"endpoint": provider.baseURL + "/chat/completions",
			"body":     body,
		},
		Status: "completed",
	}

	var responsePayload map[string]any
	if err := json.Unmarshal(responseBytes, &responsePayload); err != nil {
		call.Error = fmt.Sprintf("invalid compatibility chat json: %v", err)
		call.Status = "failed"
		return call, fmt.Errorf("%s compatibility api invalid json: %w", provider.name, err)
	}
	call.ResponsePayload = responsePayload

	if resp.StatusCode >= 400 {
		call.Error = fmt.Sprintf("%s compatibility api error: %s", provider.name, strings.TrimSpace(string(responseBytes)))
		call.Status = "failed"
		return call, fmt.Errorf("%s compatibility api error: %s", provider.name, strings.TrimSpace(string(responseBytes)))
	}

	if usage, ok := responsePayload["usage"].(map[string]any); ok {
		switch value := usage["prompt_tokens"].(type) {
		case float64:
			call.InputTokens = int(value)
		case int:
			call.InputTokens = value
		}
		switch value := usage["completion_tokens"].(type) {
		case float64:
			call.OutputTokens = int(value)
		case int:
			call.OutputTokens = value
		}
	}

	content, err := extractCompatibilityChatContent(responsePayload)
	if err != nil {
		call.Error = err.Error()
		call.Status = "failed"
		return call, err
	}

	content = extractJSONObjectString(content)
	if err := json.Unmarshal([]byte(content), output); err != nil {
		call.Error = fmt.Sprintf("decode compatibility structured output: %v", err)
		call.Status = "failed"
		return call, fmt.Errorf("decode compatibility structured output: %w", err)
	}

	if structured, ok := output.(interface{ toMap() map[string]any }); ok {
		call.StructuredOutput = structured.toMap()
	} else {
		var structuredOutput map[string]any
		if marshaled, err := json.Marshal(output); err == nil {
			_ = json.Unmarshal(marshaled, &structuredOutput)
			call.StructuredOutput = structuredOutput
		}
	}

	return call, nil
}

func extractCompatibilityChatContent(responsePayload map[string]any) (string, error) {
	choices, ok := responsePayload["choices"].([]any)
	if !ok || len(choices) == 0 {
		return "", fmt.Errorf("compatibility chat response missing choices")
	}
	firstChoice, ok := choices[0].(map[string]any)
	if !ok {
		return "", fmt.Errorf("compatibility chat choice malformed")
	}
	message, ok := firstChoice["message"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("compatibility chat response missing message")
	}
	content := strings.TrimSpace(stringValue(message["content"]))
	if content == "" {
		return "", fmt.Errorf("compatibility chat response missing content")
	}
	return content, nil
}

func extractJSONObjectString(content string) string {
	trimmed := strings.TrimSpace(content)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	trimmed = strings.TrimSpace(trimmed)
	if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
		return trimmed
	}
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start >= 0 && end > start {
		return strings.TrimSpace(trimmed[start : end+1])
	}
	return trimmed
}

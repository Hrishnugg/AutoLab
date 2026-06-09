package huggingface

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

const defaultBaseURL = "https://huggingface.co/api/models"

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	requester  *resilienthttp.Client
}

func NewClient(baseURL, token string, timeout time.Duration) *Client {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	httpClient := &http.Client{
		Timeout: timeout,
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      strings.TrimSpace(token),
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 250 * time.Millisecond}),
	}
}

func (c *Client) Name() string {
	return "huggingface"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 100 {
		maxResults = 100
	}

	queryURL, err := c.buildURL(req.Query, req.Topics, maxResults)
	if err != nil {
		return discoverysources.DiscoverResult{}, err
	}

	resp, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		if c.token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+c.token)
		}
		return httpReq, nil
	})
	if err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return discoverysources.DiscoverResult{}, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var payload []model
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode response: %w", err)
	}

	items := make([]discoverysources.Item, 0, len(payload))
	for index, entry := range payload {
		item := normalizeModel(entry, index)
		if req.Since != nil && item.UpdatedAt != nil && item.UpdatedAt.Before(req.Since.UTC()) {
			continue
		}
		items = append(items, item)
	}

	return discoverysources.DiscoverResult{
		Source:     c.Name(),
		TopicShard: strings.TrimSpace(req.TopicShard),
		RunMode:    req.RunMode,
		Query:      strings.TrimSpace(req.Query),
		Items:      items,
	}, nil
}

func (c *Client) do(ctx context.Context, build resilienthttp.RequestBuilder) (*http.Response, error) {
	if c.requester != nil {
		return c.requester.Do(ctx, build)
	}
	return resilienthttp.New(c.httpClient, resilienthttp.Policy{}).Do(ctx, build)
}

func (c *Client) buildURL(query string, topics []string, maxResults int) (string, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}

	searchQuery := strings.TrimSpace(query)
	if searchQuery == "" && len(topics) > 0 {
		searchQuery = strings.Join(nonEmpty(topics), " ")
	}
	if searchQuery == "" {
		searchQuery = "agents"
	}

	params := parsed.Query()
	params.Set("search", searchQuery)
	params.Set("limit", strconv.Itoa(maxResults))
	params.Set("sort", "downloads")
	params.Set("direction", "-1")
	params.Set("full", "true")
	parsed.RawQuery = params.Encode()
	return parsed.String(), nil
}

func normalizeModel(entry model, rank int) discoverysources.Item {
	title := strings.TrimSpace(entry.ModelID)
	summary := strings.TrimSpace(entry.CardData.Summary)
	if summary == "" {
		summary = strings.TrimSpace(entry.Description)
	}
	if summary == "" {
		summary = fmt.Sprintf("Hugging Face model %s", title)
	}

	tags := dedupe(append([]string{}, entry.Tags...))
	if pipeline := strings.TrimSpace(entry.PipelineTag); pipeline != "" {
		tags = append(tags, pipeline)
	}

	metadata := map[string]any{
		"kind":               "model",
		"model_id":           title,
		"pipeline_tag":       strings.TrimSpace(entry.PipelineTag),
		"downloads":          entry.Downloads,
		"likes":              entry.Likes,
		"sha":                strings.TrimSpace(entry.SHA),
		"gated":              entry.Gated,
		"rank_within_source": rank + 1,
	}

	return discoverysources.Item{
		Kind:         "model",
		Source:       "huggingface",
		ExternalID:   title,
		Title:        title,
		Summary:      summary,
		CanonicalURL: "https://huggingface.co/" + title,
		PublishedAt:  parseTimestamp(entry.CreatedAt),
		UpdatedAt:    parseTimestamp(entry.LastModified),
		Authors:      nonEmpty([]string{entry.Author}),
		Tags:         dedupe(tags),
		Metadata:     metadata,
	}
}

func parseTimestamp(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil
	}
	return &parsed
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func dedupe(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

type model struct {
	ModelID      string   `json:"id"`
	Author       string   `json:"author"`
	Description  string   `json:"description"`
	PipelineTag  string   `json:"pipeline_tag"`
	SHA          string   `json:"sha"`
	Downloads    int      `json:"downloads"`
	Likes        int      `json:"likes"`
	Gated        any      `json:"gated"`
	CreatedAt    string   `json:"createdAt"`
	LastModified string   `json:"lastModified"`
	Tags         []string `json:"tags"`
	CardData     struct {
		Summary string `json:"summary"`
	} `json:"cardData"`
}

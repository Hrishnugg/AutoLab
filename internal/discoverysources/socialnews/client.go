package socialnews

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

const (
	defaultTimeout = 90 * time.Second
	defaultPages   = 3
)

type Client struct {
	pythonBin    string
	workerPath   string
	searchEngine string
	timeout      time.Duration
	maxPages     int
}

type workerRequest struct {
	Query        string     `json:"query"`
	TopicShard   string     `json:"topic_shard,omitempty"`
	SearchEngine string     `json:"search_engine"`
	MaxResults   int        `json:"max_results"`
	MaxPages     int        `json:"max_pages"`
	Since        *time.Time `json:"since,omitempty"`
}

type workerResponse struct {
	Items []discoverysources.Item `json:"items"`
}

type queryPack struct {
	Name       string
	Channel    string
	Query      string
	MaxResults int
}

func NewClient(pythonBin string, workerPath string, searchEngine string, timeout time.Duration, maxPages int) *Client {
	pythonBin = strings.TrimSpace(pythonBin)
	if pythonBin == "" {
		pythonBin = "python3"
	}
	searchEngine = strings.TrimSpace(searchEngine)
	if searchEngine == "" {
		searchEngine = "DuckDuckGo"
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if maxPages <= 0 {
		maxPages = defaultPages
	}
	return &Client{
		pythonBin:    pythonBin,
		workerPath:   strings.TrimSpace(workerPath),
		searchEngine: searchEngine,
		timeout:      timeout,
		maxPages:     maxPages,
	}
}

func (c *Client) Name() string {
	return "socialnews"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	if c.workerPath == "" {
		return discoverysources.DiscoverResult{Source: c.Name()}, discoverysources.ErrNotImplemented
	}

	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 8
	}
	if maxResults > 24 {
		maxResults = 24
	}

	packs := buildQueryPacks(req, maxResults)
	items := make([]discoverysources.Item, 0, maxResults)
	errors := make([]string, 0)
	seen := make(map[string]struct{})

	for _, pack := range packs {
		discovered, err := c.runWorker(ctx, req, pack)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", pack.Name, err))
			continue
		}
		for _, item := range discovered {
			item = normalizeItem(item, req.TopicShard, pack)
			key := dedupeKey(item)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, item)
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		left := rankScore(items[i])
		right := rankScore(items[j])
		if left == right {
			return items[i].Title < items[j].Title
		}
		return left < right
	})
	if len(items) > maxResults {
		items = items[:maxResults]
	}

	if len(items) == 0 && len(errors) == len(packs) && len(errors) > 0 {
		return discoverysources.DiscoverResult{}, fmt.Errorf("socialnews discovery failed: %s", strings.Join(errors, "; "))
	}

	return discoverysources.DiscoverResult{
		Source:     c.Name(),
		TopicShard: strings.TrimSpace(req.TopicShard),
		RunMode:    "interactive_web",
		Query:      strings.TrimSpace(req.Query),
		Items:      rankItems(items),
	}, nil
}

func (c *Client) runWorker(ctx context.Context, req discoverysources.DiscoverRequest, pack queryPack) ([]discoverysources.Item, error) {
	timeout := c.timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}
	workerCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload := workerRequest{
		Query:        pack.Query,
		TopicShard:   strings.TrimSpace(req.TopicShard),
		SearchEngine: firstNonEmpty(req.SearchEngine, c.searchEngine),
		MaxResults:   maxInt(pack.MaxResults, 1),
		MaxPages:     maxInt(req.MaxPages, c.maxPages),
		Since:        req.Since,
	}
	input, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	cmd := exec.CommandContext(workerCtx, c.pythonBin, c.workerPath)
	cmd.Stdin = bytes.NewReader(input)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			return nil, fmt.Errorf("browser worker failed: %s", strings.TrimSpace(stderr.String()))
		}
		return nil, fmt.Errorf("browser worker failed: %w", err)
	}

	var response workerResponse
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return nil, fmt.Errorf("decode worker response: %w", err)
	}
	return response.Items, nil
}

func buildQueryPacks(req discoverysources.DiscoverRequest, maxResults int) []queryPack {
	query := strings.TrimSpace(req.Query)
	if query == "" && len(req.Topics) > 0 {
		query = strings.Join(nonEmpty(req.Topics), " ")
	}
	if query == "" {
		query = defaultTopicQuery(strings.TrimSpace(req.TopicShard))
	}

	base := collapseWhitespace(query)
	perPack := maxResults / 4
	if perPack < 2 {
		perPack = 2
	}

	return []queryPack{
		{
			Name:       "hacker_news",
			Channel:    "hacker_news",
			Query:      collapseWhitespace(`site:news.ycombinator.com ` + base),
			MaxResults: perPack,
		},
		{
			Name:       "reddit_ml",
			Channel:    "reddit_ml",
			Query:      collapseWhitespace(`site:reddit.com/r/MachineLearning ` + base),
			MaxResults: perPack,
		},
		{
			Name:       "official_ai_news",
			Channel:    "official_news",
			Query:      collapseWhitespace(`site:ai.meta.com/blog OR site:blogs.nvidia.com OR site:mistral.ai/news ` + base),
			MaxResults: perPack,
		},
		{
			Name:       "official_ai_news_secondary",
			Channel:    "official_news",
			Query:      collapseWhitespace(`site:cohere.com/blog OR site:stability.ai/news OR site:blog.google/technology/ai ` + base),
			MaxResults: perPack,
		},
	}
}

func normalizeItem(item discoverysources.Item, topicShard string, pack queryPack) discoverysources.Item {
	kind := inferKind(item)
	tags := dedupe(append([]string{}, item.Tags...))
	tags = append(tags, pack.Channel)
	if strings.TrimSpace(topicShard) != "" {
		tags = append(tags, strings.TrimSpace(topicShard))
	}
	metadata := cloneMetadata(item.Metadata)
	metadata["kind"] = kind
	metadata["signal_family"] = "social_news"
	metadata["social_channel"] = pack.Channel
	metadata["social_pack"] = pack.Name
	metadata["query"] = pack.Query
	metadata["domain"] = normalizedHost(item.CanonicalURL)
	return discoverysources.Item{
		Kind:         kind,
		Source:       "socialnews",
		ExternalID:   firstNonEmpty(item.ExternalID, item.CanonicalURL, item.Title),
		Title:        strings.TrimSpace(item.Title),
		Summary:      strings.TrimSpace(item.Summary),
		CanonicalURL: strings.TrimSpace(item.CanonicalURL),
		PDFURL:       strings.TrimSpace(item.PDFURL),
		PublishedAt:  item.PublishedAt,
		UpdatedAt:    item.UpdatedAt,
		Authors:      append([]string{}, item.Authors...),
		Tags:         dedupe(tags),
		Metadata:     metadata,
	}
}

func inferKind(item discoverysources.Item) string {
	url := strings.ToLower(strings.TrimSpace(item.CanonicalURL))
	switch {
	case strings.Contains(url, "github.com"):
		return "repo"
	case strings.Contains(url, "huggingface.co"):
		return "model"
	case strings.Contains(url, "arxiv.org"), strings.Contains(url, "openreview.net"):
		return "paper"
	default:
		return "blog_post"
	}
}

func defaultTopicQuery(topicShard string) string {
	switch strings.TrimSpace(topicShard) {
	case "agents":
		return "autonomous agents tool use reasoning releases"
	case "foundation_models":
		return "foundation models llm release benchmark"
	case "multimodal":
		return "multimodal model release benchmark"
	case "ml_systems":
		return "inference serving optimization release"
	case "open_source_repos":
		return "open source ai repo release"
	case "model_releases":
		return "model release leaderboard benchmark"
	default:
		return "latest ai releases benchmark announcements"
	}
}

func cloneMetadata(metadata map[string]any) map[string]any {
	if metadata == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(metadata)+4)
	for key, value := range metadata {
		out[key] = value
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

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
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

func maxInt(values ...int) int {
	best := 0
	for _, value := range values {
		if value > best {
			best = value
		}
	}
	return best
}

func normalizedHost(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(strings.TrimPrefix(trimmed, "https://"), "http://"), "/")
	host := strings.ToLower(strings.TrimPrefix(parts[0], "www."))
	return host
}

func dedupeKey(item discoverysources.Item) string {
	return strings.ToLower(firstNonEmpty(item.CanonicalURL, item.ExternalID, item.Title))
}

func rankScore(item discoverysources.Item) int {
	value, ok := item.Metadata["rank_within_source"]
	if !ok {
		return 1_000_000
	}
	switch typed := value.(type) {
	case int:
		return typed
	case float64:
		return int(typed)
	default:
		return 1_000_000
	}
}

func rankItems(items []discoverysources.Item) []discoverysources.Item {
	for index := range items {
		if items[index].Metadata == nil {
			items[index].Metadata = map[string]any{}
		}
		items[index].Metadata["rank_within_source"] = index + 1
	}
	return items
}

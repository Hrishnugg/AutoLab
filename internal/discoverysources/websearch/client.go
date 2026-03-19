package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

type Client struct {
	pythonBin        string
	workerPath       string
	searchEngine     string
	allowlistProfile string
	authProfileDir   string
	timeout          time.Duration
	maxPages         int
}

type workerRequest struct {
	Query            string     `json:"query"`
	TopicShard       string     `json:"topic_shard,omitempty"`
	SearchEngine     string     `json:"search_engine"`
	AllowlistProfile string     `json:"allowlist_profile,omitempty"`
	AuthProfile      string     `json:"auth_profile,omitempty"`
	MaxResults       int        `json:"max_results"`
	MaxPages         int        `json:"max_pages"`
	Since            *time.Time `json:"since,omitempty"`
}

type workerResponse struct {
	Items []discoverysources.Item `json:"items"`
}

func NewClient(pythonBin string, workerPath string, searchEngine string, allowlistProfile string, authProfileDir string, timeout time.Duration, maxPages int) *Client {
	pythonBin = strings.TrimSpace(pythonBin)
	if pythonBin == "" {
		pythonBin = "python3"
	}
	workerPath = strings.TrimSpace(workerPath)
	searchEngine = strings.TrimSpace(searchEngine)
	if searchEngine == "" {
		searchEngine = "DuckDuckGo"
	}
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	if maxPages <= 0 {
		maxPages = 5
	}
	return &Client{
		pythonBin:        pythonBin,
		workerPath:       workerPath,
		searchEngine:     searchEngine,
		allowlistProfile: strings.TrimSpace(allowlistProfile),
		authProfileDir:   strings.TrimSpace(authProfileDir),
		timeout:          timeout,
		maxPages:         maxPages,
	}
}

func (c *Client) Name() string {
	return "websearch"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	if c.workerPath == "" {
		return discoverysources.DiscoverResult{Source: c.Name()}, discoverysources.ErrNotImplemented
	}

	timeout := c.timeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}
	workerCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	payload := workerRequest{
		Query:            strings.TrimSpace(req.Query),
		TopicShard:       strings.TrimSpace(req.TopicShard),
		SearchEngine:     coalesceString(req.SearchEngine, c.searchEngine),
		AllowlistProfile: coalesceString(req.AllowlistProfile, c.allowlistProfile),
		AuthProfile:      coalesceString(req.AuthProfile, c.authProfileDir),
		MaxResults:       maxInt(req.MaxResults, 8),
		MaxPages:         maxInt(req.MaxPages, c.maxPages),
		Since:            req.Since,
	}
	input, err := json.Marshal(payload)
	if err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("marshal websearch worker request: %w", err)
	}

	cmd := exec.CommandContext(workerCtx, c.pythonBin, c.workerPath)
	cmd.Stdin = bytes.NewReader(input)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if stderr.Len() > 0 {
			return discoverysources.DiscoverResult{}, fmt.Errorf("browser use worker failed: %s", strings.TrimSpace(stderr.String()))
		}
		return discoverysources.DiscoverResult{}, fmt.Errorf("browser use worker failed: %w", err)
	}

	var response workerResponse
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode websearch worker response: %w", err)
	}

	return discoverysources.DiscoverResult{
		Source:     c.Name(),
		TopicShard: strings.TrimSpace(req.TopicShard),
		RunMode:    "interactive_web",
		Query:      strings.TrimSpace(req.Query),
		Items:      response.Items,
	}, nil
}

func coalesceString(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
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

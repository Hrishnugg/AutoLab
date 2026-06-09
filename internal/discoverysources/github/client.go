package github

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

const defaultBaseURL = "https://api.github.com/search/repositories"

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
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 2 * time.Second}),
	}
}

func (c *Client) Name() string {
	return "github"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 100 {
		maxResults = 100
	}

	queryURL, err := c.buildURL(req.Query, req.Topics, req.Since, maxResults)
	if err != nil {
		return discoverysources.DiscoverResult{}, err
	}

	resp, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		httpReq.Header.Set("Accept", "application/vnd.github+json")
		httpReq.Header.Set("X-GitHub-Api-Version", "2022-11-28")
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

	var payload searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode response: %w", err)
	}

	items := make([]discoverysources.Item, 0, len(payload.Items))
	for index, repo := range payload.Items {
		items = append(items, normalizeRepository(repo, index))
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

func (c *Client) buildURL(query string, topics []string, since *time.Time, maxResults int) (string, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}

	searchQuery := strings.TrimSpace(query)
	if searchQuery == "" && len(topics) > 0 {
		searchQuery = strings.Join(nonEmpty(topics), " ")
	}
	if searchQuery == "" {
		searchQuery = "machine learning OR ai"
	}
	if since != nil {
		searchQuery = strings.TrimSpace(searchQuery + " pushed:>=" + since.UTC().Format("2006-01-02"))
	}

	params := parsed.Query()
	params.Set("q", searchQuery)
	params.Set("sort", "updated")
	params.Set("order", "desc")
	params.Set("per_page", strconv.Itoa(maxResults))
	parsed.RawQuery = params.Encode()
	return parsed.String(), nil
}

func normalizeRepository(repo repository, rank int) discoverysources.Item {
	publishedAt := parseTime(repo.CreatedAt)
	updatedAt := parseTime(repo.UpdatedAt)
	tags := append([]string{}, repo.Topics...)
	if language := strings.TrimSpace(repo.Language); language != "" {
		tags = append(tags, language)
	}

	metadata := map[string]any{
		"kind":               "repo",
		"full_name":          strings.TrimSpace(repo.FullName),
		"default_branch":     strings.TrimSpace(repo.DefaultBranch),
		"language":           strings.TrimSpace(repo.Language),
		"stargazers_count":   repo.StargazersCount,
		"forks_count":        repo.ForksCount,
		"watchers_count":     repo.WatchersCount,
		"open_issues_count":  repo.OpenIssuesCount,
		"archived":           repo.Archived,
		"disabled":           repo.Disabled,
		"license":            strings.TrimSpace(repo.License.Key),
		"rank_within_source": rank + 1,
	}

	authors := []string{}
	if owner := strings.TrimSpace(repo.Owner.Login); owner != "" {
		authors = append(authors, owner)
	}

	return discoverysources.Item{
		Kind:         "repo",
		Source:       "github",
		ExternalID:   strconv.FormatInt(repo.ID, 10),
		Title:        strings.TrimSpace(repo.FullName),
		Summary:      strings.TrimSpace(repo.Description),
		CanonicalURL: strings.TrimSpace(repo.HTMLURL),
		PublishedAt:  publishedAt,
		UpdatedAt:    updatedAt,
		Authors:      authors,
		Tags:         dedupe(tags),
		Metadata:     metadata,
	}
}

func parseTime(value string) *time.Time {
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

type searchResponse struct {
	Items []repository `json:"items"`
}

type repository struct {
	ID              int64    `json:"id"`
	FullName        string   `json:"full_name"`
	HTMLURL         string   `json:"html_url"`
	Description     string   `json:"description"`
	Language        string   `json:"language"`
	DefaultBranch   string   `json:"default_branch"`
	Topics          []string `json:"topics"`
	StargazersCount int      `json:"stargazers_count"`
	ForksCount      int      `json:"forks_count"`
	WatchersCount   int      `json:"watchers_count"`
	OpenIssuesCount int      `json:"open_issues_count"`
	Archived        bool     `json:"archived"`
	Disabled        bool     `json:"disabled"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
	Owner           struct {
		Login string `json:"login"`
	} `json:"owner"`
	License struct {
		Key string `json:"key"`
	} `json:"license"`
}

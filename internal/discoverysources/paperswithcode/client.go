package paperswithcode

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

const defaultBaseURL = "https://huggingface.co/papers/trending"

var dailyPapersPropsPattern = regexp.MustCompile(`data-target="DailyPapers"\s+data-props="([^"]+)"`)

type Client struct {
	baseURL    string
	httpClient *http.Client
	requester  *resilienthttp.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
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
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 500 * time.Millisecond}),
	}
}

func (c *Client) Name() string {
	return "paperswithcode"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	resp, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		return httpReq, nil
	})
	if err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		message := strings.TrimSpace(string(body))
		if message != "" {
			return discoverysources.DiscoverResult{}, fmt.Errorf("unexpected status code: %d: %s", resp.StatusCode, message)
		}
		return discoverysources.DiscoverResult{}, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	page, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("read response: %w", err)
	}

	payloadJSON, err := extractDailyPapersProps(page)
	if err != nil {
		return discoverysources.DiscoverResult{}, err
	}

	var payload dailyPapersPayload
	if err := json.Unmarshal(payloadJSON, &payload); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode daily papers payload: %w", err)
	}

	items := filterDailyPaperItems(payload.DailyPapers, req.Query, req.MaxResults)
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

func extractDailyPapersProps(page []byte) ([]byte, error) {
	matches := dailyPapersPropsPattern.FindSubmatch(page)
	if len(matches) < 2 {
		return nil, fmt.Errorf("daily papers payload not found")
	}
	return []byte(html.UnescapeString(string(matches[1]))), nil
}

func filterDailyPaperItems(entries []dailyPaperEntry, query string, maxResults int) []discoverysources.Item {
	if maxResults <= 0 {
		maxResults = 10
	}

	terms := queryTerms(query)
	items := make([]discoverysources.Item, 0, len(entries))
	for index, entry := range entries {
		item := normalizeDailyPaper(entry, index)
		if len(terms) > 0 && !matchesTerms(item, terms) {
			continue
		}
		items = append(items, item)
	}

	sort.SliceStable(items, func(i, j int) bool {
		leftScore := intMetadata(items[i].Metadata, "upvotes")
		rightScore := intMetadata(items[j].Metadata, "upvotes")
		if leftScore == rightScore {
			leftStars := intMetadata(items[i].Metadata, "github_stars")
			rightStars := intMetadata(items[j].Metadata, "github_stars")
			return leftStars > rightStars
		}
		return leftScore > rightScore
	})

	if len(items) > maxResults {
		items = items[:maxResults]
	}
	return items
}

func normalizeDailyPaper(entry dailyPaperEntry, rank int) discoverysources.Item {
	publishedAt := parseTime(firstNonEmpty(entry.PublishedAt, entry.Paper.PublishedAt))
	title := collapseWhitespace(firstNonEmpty(entry.Paper.Title, entry.Title))
	summary := collapseWhitespace(firstNonEmpty(entry.Paper.AISummary, entry.Paper.Summary, entry.Summary))
	paperID := strings.TrimSpace(entry.Paper.ID)
	canonicalURL := strings.TrimSpace(entry.Paper.CanonicalURL())
	pdfURL := ""
	if looksLikeArxivID(paperID) {
		pdfURL = "https://arxiv.org/pdf/" + paperID + ".pdf"
	}

	authors := make([]string, 0, len(entry.Paper.Authors))
	for _, author := range entry.Paper.Authors {
		name := strings.TrimSpace(author.Name)
		if name != "" {
			authors = append(authors, name)
		}
	}

	tags := dedupe(append([]string{}, entry.Paper.AIKeywords...))
	if organization := strings.TrimSpace(entry.Paper.Organization.Name); organization != "" {
		tags = append(tags, organization)
	}

	metadata := map[string]any{
		"kind":               "paper",
		"paper_id":           paperID,
		"project_page":       strings.TrimSpace(entry.Paper.ProjectPage),
		"github_repo":        strings.TrimSpace(entry.Paper.GitHubRepo),
		"github_stars":       entry.Paper.GitHubStars,
		"upvotes":            entry.Paper.Upvotes,
		"ai_summary":         strings.TrimSpace(entry.Paper.AISummary),
		"ai_keywords":        dedupe(entry.Paper.AIKeywords),
		"organization":       strings.TrimSpace(entry.Paper.Organization.Name),
		"submitted_by":       strings.TrimSpace(entry.Paper.SubmittedBy.Name),
		"rank_within_source": rank + 1,
	}
	if looksLikeArxivID(paperID) {
		metadata["arxiv_id"] = paperID
	}

	return discoverysources.Item{
		Kind:         "paper",
		Source:       "paperswithcode",
		ExternalID:   firstNonEmpty(paperID, canonicalURL, title),
		Title:        title,
		Summary:      summary,
		CanonicalURL: canonicalURL,
		PDFURL:       pdfURL,
		PublishedAt:  publishedAt,
		Authors:      authors,
		Tags:         dedupe(tags),
		Metadata:     metadata,
	}
}

func queryTerms(query string) []string {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	out := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.Trim(term, ".,:;!?()[]{}\"'")
		if len(term) < 3 {
			continue
		}
		out = append(out, term)
	}
	return dedupe(out)
}

func matchesTerms(item discoverysources.Item, terms []string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		item.Title,
		item.Summary,
		stringMetadata(item.Metadata, "ai_summary"),
		stringMetadata(item.Metadata, "project_page"),
		stringMetadata(item.Metadata, "github_repo"),
		strings.Join(item.Tags, " "),
		strings.Join(item.Authors, " "),
	}, " "))
	for _, term := range terms {
		if strings.Contains(haystack, term) {
			return true
		}
	}
	return false
}

func stringMetadata(metadata map[string]any, key string) string {
	value, ok := metadata[key]
	if !ok {
		return ""
	}
	typed, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(typed)
}

func intMetadata(metadata map[string]any, key string) int {
	value, ok := metadata[key]
	if !ok {
		return 0
	}
	switch typed := value.(type) {
	case int:
		return typed
	case float64:
		return int(typed)
	default:
		return 0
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

func looksLikeArxivID(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if strings.Count(value, ".") != 1 {
		return false
	}
	parts := strings.SplitN(value, ".", 2)
	return len(parts[0]) == 4 && len(parts[1]) >= 4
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

type dailyPapersPayload struct {
	DailyPapers []dailyPaperEntry `json:"dailyPapers"`
}

type dailyPaperEntry struct {
	PublishedAt string            `json:"publishedAt"`
	Title       string            `json:"title"`
	Summary     string            `json:"summary"`
	Paper       dailyPaperPayload `json:"paper"`
}

type dailyPaperPayload struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	AISummary   string   `json:"ai_summary"`
	ProjectPage string   `json:"projectPage"`
	GitHubRepo  string   `json:"githubRepo"`
	GitHubStars int      `json:"githubStars"`
	Upvotes     int      `json:"upvotes"`
	PublishedAt string   `json:"publishedAt"`
	AIKeywords  []string `json:"ai_keywords"`
	Authors     []struct {
		Name string `json:"name"`
	} `json:"authors"`
	SubmittedBy struct {
		Name string `json:"name"`
	} `json:"submittedBy"`
	Organization struct {
		Name string `json:"name"`
	} `json:"organization"`
}

func (p dailyPaperPayload) CanonicalURL() string {
	if strings.TrimSpace(p.ID) == "" {
		return ""
	}
	return "https://huggingface.co/papers/" + strings.TrimSpace(p.ID)
}

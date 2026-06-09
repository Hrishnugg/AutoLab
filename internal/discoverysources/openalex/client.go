package openalex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

const defaultBaseURL = "https://api.openalex.org/works"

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
		baseURL:    baseURL,
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 250 * time.Millisecond}),
	}
}

func (c *Client) Name() string {
	return "openalex"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 200 {
		maxResults = 200
	}

	queryURL, err := c.buildURL(req.Query, req.Topics, req.Since, req.Until, maxResults)
	if err != nil {
		return discoverysources.DiscoverResult{}, err
	}

	resp, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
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
		return discoverysources.DiscoverResult{}, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var payload worksResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode response: %w", err)
	}

	items := make([]discoverysources.Item, 0, len(payload.Results))
	for index, result := range payload.Results {
		items = append(items, normalizeWork(result, index))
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

func (c *Client) buildURL(query string, topics []string, since, until *time.Time, maxResults int) (string, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}

	searchQuery := strings.TrimSpace(query)
	if searchQuery == "" && len(topics) > 0 {
		searchQuery = strings.Join(nonEmpty(topics), " ")
	}

	params := parsed.Query()
	if searchQuery != "" {
		params.Set("search", searchQuery)
	}
	params.Set("per-page", fmt.Sprintf("%d", maxResults))
	params.Set("sort", "publication_date:desc")

	filters := make([]string, 0, 2)
	if since != nil {
		filters = append(filters, fmt.Sprintf("from_publication_date:%s", since.UTC().Format("2006-01-02")))
	}
	if until != nil {
		filters = append(filters, fmt.Sprintf("to_publication_date:%s", until.UTC().Format("2006-01-02")))
	}
	if len(filters) > 0 {
		params.Set("filter", strings.Join(filters, ","))
	}

	parsed.RawQuery = params.Encode()
	return parsed.String(), nil
}

func normalizeWork(work rawWork, rank int) discoverysources.Item {
	publishedAt := parseDate(work.PublicationDate)
	updatedAt := parseDate(work.UpdatedDate)
	openAlexID := strings.TrimSpace(work.ID)

	canonicalURL := strings.TrimSpace(work.PrimaryLocation.LandingPageURL)
	if canonicalURL == "" {
		canonicalURL = openAlexID
	}

	pdfURL := strings.TrimSpace(work.BestOALocation.PDFURL)
	if pdfURL == "" {
		pdfURL = strings.TrimSpace(work.PrimaryLocation.PDFURL)
	}

	authors := make([]string, 0, len(work.Authorships))
	for _, authorship := range work.Authorships {
		name := strings.TrimSpace(authorship.Author.DisplayName)
		if name != "" {
			authors = append(authors, name)
		}
	}

	tags := make([]string, 0, len(work.Concepts))
	for _, concept := range work.Concepts {
		name := strings.TrimSpace(concept.DisplayName)
		if name != "" {
			tags = append(tags, name)
		}
	}

	metadata := map[string]any{
		"kind":               "paper",
		"openalex_id":        openAlexID,
		"doi":                strings.TrimSpace(work.DOI),
		"arxiv_id":           extractArxivID(firstNonEmpty(canonicalURL, pdfURL)),
		"cited_by_count":     work.CitedByCount,
		"publication_year":   work.PublicationYear,
		"publication_date":   strings.TrimSpace(work.PublicationDate),
		"updated_date":       strings.TrimSpace(work.UpdatedDate),
		"type":               strings.TrimSpace(work.Type),
		"primary_topic":      strings.TrimSpace(work.PrimaryTopic.DisplayName),
		"relevance_score":    work.RelevanceScore,
		"best_oa_pdf_url":    strings.TrimSpace(work.BestOALocation.PDFURL),
		"landing_page_url":   strings.TrimSpace(work.PrimaryLocation.LandingPageURL),
		"open_access_is_oa":  work.OpenAccess.IsOA,
		"rank_within_source": rank + 1,
	}

	return discoverysources.Item{
		Kind:         "paper",
		Source:       "openalex",
		ExternalID:   extractExternalID(openAlexID),
		Title:        collapseWhitespace(work.DisplayName),
		Summary:      collapseWhitespace(reconstructAbstract(work.AbstractInvertedIndex)),
		CanonicalURL: canonicalURL,
		PDFURL:       pdfURL,
		PublishedAt:  publishedAt,
		UpdatedAt:    updatedAt,
		Authors:      authors,
		Tags:         tags,
		Metadata:     metadata,
	}
}

func parseDate(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	layouts := []string{
		time.RFC3339,
		"2006-01-02",
	}

	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return &parsed
		}
	}

	return nil
}

func extractExternalID(openAlexID string) string {
	parsed, err := url.Parse(strings.TrimSpace(openAlexID))
	if err != nil {
		return strings.TrimSpace(openAlexID)
	}
	return path.Base(parsed.Path)
}

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func nonEmpty(in []string) []string {
	out := make([]string, 0, len(in))
	for _, value := range in {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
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

func extractArxivID(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if !strings.Contains(value, "arxiv.org/") {
		return ""
	}
	if idx := strings.Index(value, "/abs/"); idx >= 0 {
		return normalizeArxivID(value[idx+5:])
	}
	if idx := strings.Index(value, "/pdf/"); idx >= 0 {
		return normalizeArxivID(value[idx+5:])
	}
	return ""
}

func normalizeArxivID(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.TrimPrefix(value, "arxiv:")
	value = strings.TrimSuffix(value, ".pdf")
	return value
}

func reconstructAbstract(inverted map[string][]int) string {
	if len(inverted) == 0 {
		return ""
	}

	type tokenPos struct {
		pos   int
		token string
	}

	positions := make([]tokenPos, 0, len(inverted)*2)
	for token, indexes := range inverted {
		for _, idx := range indexes {
			if idx < 0 {
				continue
			}
			positions = append(positions, tokenPos{pos: idx, token: token})
		}
	}
	if len(positions) == 0 {
		return ""
	}

	sort.Slice(positions, func(i, j int) bool {
		return positions[i].pos < positions[j].pos
	})

	maxPos := positions[len(positions)-1].pos
	words := make([]string, maxPos+1)
	for _, p := range positions {
		if p.pos >= 0 && p.pos < len(words) {
			words[p.pos] = p.token
		}
	}

	joined := strings.Join(words, " ")
	return strings.Join(strings.Fields(joined), " ")
}

type worksResponse struct {
	Results []rawWork `json:"results"`
}

type rawWork struct {
	ID                    string           `json:"id"`
	DOI                   string           `json:"doi"`
	DisplayName           string           `json:"display_name"`
	AbstractInvertedIndex map[string][]int `json:"abstract_inverted_index"`
	PublicationYear       int              `json:"publication_year"`
	PublicationDate       string           `json:"publication_date"`
	UpdatedDate           string           `json:"updated_date"`
	Type                  string           `json:"type"`
	CitedByCount          int              `json:"cited_by_count"`
	RelevanceScore        float64          `json:"relevance_score"`
	PrimaryLocation       rawLocation      `json:"primary_location"`
	BestOALocation        rawLocation      `json:"best_oa_location"`
	OpenAccess            rawOpenAccess    `json:"open_access"`
	Authorships           []rawAuthorship  `json:"authorships"`
	Concepts              []rawConcept     `json:"concepts"`
	PrimaryTopic          rawConcept       `json:"primary_topic"`
}

type rawLocation struct {
	LandingPageURL string `json:"landing_page_url"`
	PDFURL         string `json:"pdf_url"`
}

type rawOpenAccess struct {
	IsOA bool `json:"is_oa"`
}

type rawAuthorship struct {
	Author rawAuthor `json:"author"`
}

type rawAuthor struct {
	DisplayName string `json:"display_name"`
}

type rawConcept struct {
	DisplayName string `json:"display_name"`
}

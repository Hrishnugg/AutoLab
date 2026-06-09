package semanticscholar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

const defaultBaseURL = "https://api.semanticscholar.org/graph/v1/paper/search/bulk"

type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
	requester  *resilienthttp.Client
}

func NewClient(baseURL, apiKey string, timeout time.Duration) *Client {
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
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: time.Second}),
	}
}

func (c *Client) Name() string {
	return "semanticscholar"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 100 {
		maxResults = 100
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
		if c.apiKey != "" {
			httpReq.Header.Set("x-api-key", c.apiKey)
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

	var payload searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return discoverysources.DiscoverResult{}, fmt.Errorf("decode response: %w", err)
	}

	items := make([]discoverysources.Item, 0, len(payload.Data))
	for index, paper := range payload.Data {
		items = append(items, normalizePaper(paper, index))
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
	if searchQuery == "" {
		searchQuery = "artificial intelligence machine learning"
	}

	params := parsed.Query()
	params.Set("query", searchQuery)
	params.Set("limit", strconv.Itoa(maxResults))
	params.Set("fields", strings.Join([]string{
		"title",
		"abstract",
		"url",
		"publicationTypes",
		"publicationDate",
		"year",
		"venue",
		"citationCount",
		"authors",
		"externalIds",
		"openAccessPdf",
	}, ","))
	if yearRange := buildYearRange(since, until); yearRange != "" {
		params.Set("year", yearRange)
	}

	parsed.RawQuery = params.Encode()
	return parsed.String(), nil
}

func buildYearRange(since, until *time.Time) string {
	switch {
	case since != nil && until != nil:
		startYear := since.UTC().Year()
		endYear := until.UTC().Year()
		if endYear < startYear {
			startYear, endYear = endYear, startYear
		}
		if startYear == endYear {
			return strconv.Itoa(startYear)
		}
		return fmt.Sprintf("%d-%d", startYear, endYear)
	case since != nil:
		return fmt.Sprintf("%d-", since.UTC().Year())
	case until != nil:
		return strconv.Itoa(until.UTC().Year())
	default:
		return ""
	}
}

func normalizePaper(paper rawPaper, rank int) discoverysources.Item {
	publishedAt := parseDate(paper.PublicationDate)
	authors := make([]string, 0, len(paper.Authors))
	for _, author := range paper.Authors {
		name := strings.TrimSpace(author.Name)
		if name != "" {
			authors = append(authors, name)
		}
	}

	tags := make([]string, 0, len(paper.PublicationTypes)+1)
	for _, publicationType := range paper.PublicationTypes {
		publicationType = strings.TrimSpace(publicationType)
		if publicationType != "" {
			tags = append(tags, publicationType)
		}
	}
	if venue := strings.TrimSpace(paper.Venue); venue != "" {
		tags = append(tags, venue)
	}

	canonicalURL := strings.TrimSpace(paper.URL)
	if canonicalURL == "" && strings.TrimSpace(paper.PaperID) != "" {
		canonicalURL = "https://www.semanticscholar.org/paper/" + strings.TrimSpace(paper.PaperID)
	}

	externalID := strings.TrimSpace(paper.PaperID)
	if externalID == "" && paper.CorpusID > 0 {
		externalID = strconv.FormatInt(paper.CorpusID, 10)
	}
	if externalID == "" {
		externalID = canonicalURL
	}

	publicationTypes := dedupe(append([]string{}, paper.PublicationTypes...))

	metadata := map[string]any{
		"kind":               "paper",
		"paper_id":           strings.TrimSpace(paper.PaperID),
		"corpus_id":          paper.CorpusID,
		"doi":                strings.TrimSpace(paper.ExternalIDs.DOI),
		"arxiv_id":           strings.TrimSpace(paper.ExternalIDs.ArXiv),
		"citation_count":     paper.CitationCount,
		"publication_date":   strings.TrimSpace(paper.PublicationDate),
		"publication_year":   paper.Year,
		"publication_types":  publicationTypes,
		"venue":              strings.TrimSpace(paper.Venue),
		"rank_within_source": rank + 1,
	}

	return discoverysources.Item{
		Kind:         "paper",
		Source:       "semanticscholar",
		ExternalID:   externalID,
		Title:        collapseWhitespace(paper.Title),
		Summary:      collapseWhitespace(paper.Abstract),
		CanonicalURL: canonicalURL,
		PDFURL:       strings.TrimSpace(paper.OpenAccessPDF.URL),
		PublishedAt:  publishedAt,
		Authors:      authors,
		Tags:         dedupe(tags),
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

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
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
	Data []rawPaper `json:"data"`
}

type rawPaper struct {
	PaperID          string   `json:"paperId"`
	CorpusID         int64    `json:"corpusId"`
	Title            string   `json:"title"`
	Abstract         string   `json:"abstract"`
	URL              string   `json:"url"`
	PublicationDate  string   `json:"publicationDate"`
	Year             int      `json:"year"`
	Venue            string   `json:"venue"`
	CitationCount    int      `json:"citationCount"`
	PublicationTypes []string `json:"publicationTypes"`
	Authors          []struct {
		Name string `json:"name"`
	} `json:"authors"`
	ExternalIDs struct {
		DOI   string `json:"DOI"`
		ArXiv string `json:"ArXiv"`
	} `json:"externalIds"`
	OpenAccessPDF struct {
		URL string `json:"url"`
	} `json:"openAccessPdf"`
}

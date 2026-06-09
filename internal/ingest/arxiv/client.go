package arxiv

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
	requester  *resilienthttp.Client
}

type Entry struct {
	EntryID    string
	Title      string
	Summary    string
	Published  string
	Updated    string
	AbsURL     string
	PDFURL     string
	Authors    []string
	Categories []string
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	httpClient := &http.Client{
		Timeout: timeout,
	}
	return &Client{
		baseURL:    baseURL,
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 3 * time.Second}),
	}
}

func (c *Client) FetchRecent(ctx context.Context, categories []string, maxResults int) ([]Entry, error) {
	if len(categories) == 0 {
		return nil, fmt.Errorf("categories are required")
	}
	if maxResults <= 0 {
		return nil, fmt.Errorf("maxResults must be positive")
	}

	queryURL, err := c.buildURL(categories, maxResults)
	if err != nil {
		return nil, err
	}

	response, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		return request, nil
	})
	if err != nil {
		return nil, fmt.Errorf("perform request: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", response.StatusCode)
	}

	var feed feed
	if err := xml.NewDecoder(response.Body).Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode feed: %w", err)
	}

	out := make([]Entry, 0, len(feed.Entries))
	for _, raw := range feed.Entries {
		out = append(out, normalizeEntry(raw))
	}

	return out, nil
}

func (c *Client) do(ctx context.Context, build resilienthttp.RequestBuilder) (*http.Response, error) {
	if c.requester != nil {
		return c.requester.Do(ctx, build)
	}
	return resilienthttp.New(c.httpClient, resilienthttp.Policy{}).Do(ctx, build)
}

func (c *Client) buildURL(categories []string, maxResults int) (string, error) {
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}

	searchTerms := make([]string, 0, len(categories))
	for _, category := range categories {
		category = strings.TrimSpace(category)
		if category != "" {
			searchTerms = append(searchTerms, "cat:"+category)
		}
	}
	if len(searchTerms) == 0 {
		return "", fmt.Errorf("at least one valid category is required")
	}

	query := parsed.Query()
	query.Set("search_query", strings.Join(searchTerms, " OR "))
	query.Set("sortBy", "submittedDate")
	query.Set("sortOrder", "descending")
	query.Set("max_results", fmt.Sprintf("%d", maxResults))
	parsed.RawQuery = query.Encode()

	return parsed.String(), nil
}

func normalizeEntry(raw rawEntry) Entry {
	entryID := extractEntryID(raw.ID)

	authors := make([]string, 0, len(raw.Authors))
	for _, author := range raw.Authors {
		name := strings.TrimSpace(author.Name)
		if name != "" {
			authors = append(authors, name)
		}
	}

	categories := make([]string, 0, len(raw.Categories))
	for _, category := range raw.Categories {
		term := strings.TrimSpace(category.Term)
		if term != "" {
			categories = append(categories, term)
		}
	}

	absURL := strings.TrimSpace(raw.ID)
	pdfURL := ""
	for _, link := range raw.Links {
		if strings.EqualFold(link.Title, "pdf") || link.Type == "application/pdf" {
			pdfURL = strings.TrimSpace(link.Href)
			break
		}
		if link.Rel == "alternate" && link.Type == "text/html" {
			absURL = strings.TrimSpace(link.Href)
		}
	}

	return Entry{
		EntryID:    entryID,
		Title:      collapseWhitespace(raw.Title),
		Summary:    collapseWhitespace(raw.Summary),
		Published:  strings.TrimSpace(raw.Published),
		Updated:    strings.TrimSpace(raw.Updated),
		AbsURL:     absURL,
		PDFURL:     pdfURL,
		Authors:    authors,
		Categories: categories,
	}
}

func extractEntryID(rawID string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawID))
	if err != nil {
		return strings.TrimSpace(rawID)
	}

	return path.Base(parsed.Path)
}

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

type feed struct {
	Entries []rawEntry `xml:"entry"`
}

type rawEntry struct {
	ID         string        `xml:"id"`
	Title      string        `xml:"title"`
	Summary    string        `xml:"summary"`
	Published  string        `xml:"published"`
	Updated    string        `xml:"updated"`
	Authors    []rawAuthor   `xml:"author"`
	Links      []rawLink     `xml:"link"`
	Categories []rawCategory `xml:"category"`
}

type rawAuthor struct {
	Name string `xml:"name"`
}

type rawLink struct {
	Href  string `xml:"href,attr"`
	Rel   string `xml:"rel,attr"`
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
}

type rawCategory struct {
	Term string `xml:"term,attr"`
}

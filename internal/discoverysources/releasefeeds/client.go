package releasefeeds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
	"github.com/Hrishnugg/AutoLab/internal/resilienthttp"
)

const (
	defaultTimeout  = 20 * time.Second
	maxFeedBodySize = 6 * 1024 * 1024
)

type feedFormat string

const (
	formatRSS     feedFormat = "rss"
	formatAtom    feedFormat = "atom"
	formatSitemap feedFormat = "sitemap"
)

type catalogEntry struct {
	Publisher         string
	PublisherKind     string
	FeedURL           string
	FeedKind          feedFormat
	URLPrefix         string
	DefaultTags       []string
	BenchmarkKeywords []string
}

type Client struct {
	httpClient *http.Client
	requester  *resilienthttp.Client
	catalog    []catalogEntry
}

type feedEntry struct {
	ID          string
	Title       string
	Summary     string
	Link        string
	PublishedAt *time.Time
	UpdatedAt   *time.Time
	Tags        []string
	Links       []string
}

type rssDocument struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	GUID        string   `xml:"guid"`
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	Description string   `xml:"description"`
	PubDate     string   `xml:"pubDate"`
	Categories  []string `xml:"category"`
}

type atomFeed struct {
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	ID         string         `xml:"id"`
	Title      string         `xml:"title"`
	Summary    string         `xml:"summary"`
	Content    string         `xml:"content"`
	Published  string         `xml:"published"`
	Updated    string         `xml:"updated"`
	Links      []atomLink     `xml:"link"`
	Categories []atomCategory `xml:"category"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomCategory struct {
	Term string `xml:"term,attr"`
}

type sitemapIndex struct {
	Sitemaps []sitemapLocation `xml:"sitemap"`
}

type sitemapURLSet struct {
	URLs []sitemapLocation `xml:"url"`
}

type sitemapLocation struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

var (
	titleTagPattern = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	metaTagPattern  = regexp.MustCompile(`(?is)<meta\s+[^>]*>`)
	attrPattern     = regexp.MustCompile(`([a-zA-Z:_-]+)\s*=\s*["']([^"']*)["']`)
	htmlTagPattern  = regexp.MustCompile(`(?is)<[^>]+>`)
	urlPattern      = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	httpClient := &http.Client{Timeout: timeout}
	return &Client{
		httpClient: httpClient,
		requester:  resilienthttp.New(httpClient, resilienthttp.Policy{MinInterval: 250 * time.Millisecond}),
		catalog:    defaultCatalog(),
	}
}

func (c *Client) Name() string {
	return "releasefeeds"
}

func (c *Client) Discover(ctx context.Context, req discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	maxResults := req.MaxResults
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 40 {
		maxResults = 40
	}

	terms := queryTerms(req.Query)
	items := make([]discoverysources.Item, 0, maxResults)
	seen := make(map[string]struct{})
	errors := make([]string, 0)

	for _, entry := range c.catalog {
		rawEntries, err := c.fetchCatalogEntries(ctx, entry, req, maxResults)
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", entry.Publisher, err))
			continue
		}
		for _, raw := range rawEntries {
			item := normalizeEntry(entry, raw, req.TopicShard)
			if !matchesTerms(item, terms) {
				continue
			}
			if req.Since != nil && item.PublishedAt != nil && item.PublishedAt.Before(req.Since.UTC()) {
				continue
			}
			if req.Until != nil && item.PublishedAt != nil && item.PublishedAt.After(req.Until.UTC()) {
				continue
			}
			key := dedupeKey(item)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, item)
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		left := itemTime(items[i])
		right := itemTime(items[j])
		if left.Equal(right) {
			return items[i].Title < items[j].Title
		}
		return left.After(right)
	})
	if len(items) > maxResults {
		items = items[:maxResults]
	}

	if len(items) == 0 && len(errors) == len(c.catalog) && len(errors) > 0 {
		return discoverysources.DiscoverResult{}, fmt.Errorf("releasefeeds discovery failed: %s", strings.Join(errors, "; "))
	}

	return discoverysources.DiscoverResult{
		Source:     c.Name(),
		TopicShard: strings.TrimSpace(req.TopicShard),
		RunMode:    req.RunMode,
		Query:      strings.TrimSpace(req.Query),
		Items:      rankItems(items),
	}, nil
}

func (c *Client) fetchCatalogEntries(ctx context.Context, entry catalogEntry, req discoverysources.DiscoverRequest, maxResults int) ([]feedEntry, error) {
	body, err := c.fetchBody(ctx, entry.FeedURL)
	if err != nil {
		return nil, err
	}
	switch entry.FeedKind {
	case formatRSS:
		return parseRSS(body)
	case formatAtom:
		return parseAtom(body)
	case formatSitemap:
		entries, err := c.parseSitemap(ctx, entry, entry.FeedURL, 0)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(entries, func(i, j int) bool {
			left := feedEntryTime(entries[i])
			right := feedEntryTime(entries[j])
			if left.Equal(right) {
				return entries[i].Link < entries[j].Link
			}
			return left.After(right)
		})
		limit := maxResults * 3
		if limit < 12 {
			limit = 12
		}
		if len(entries) > limit {
			entries = entries[:limit]
		}
		out := make([]feedEntry, 0, len(entries))
		for _, candidate := range entries {
			enriched, err := c.enrichSitemapEntry(ctx, candidate)
			if err != nil {
				out = append(out, candidate)
				continue
			}
			out = append(out, mergeFeedEntry(candidate, enriched))
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported release feed format %q", entry.FeedKind)
	}
}

func (c *Client) fetchBody(ctx context.Context, rawURL string) ([]byte, error) {
	resp, err := c.do(ctx, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, fmt.Errorf("build request: %w", err)
		}
		return req, nil
	})
	if err != nil {
		return nil, fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBodySize))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return body, nil
}

func (c *Client) do(ctx context.Context, build resilienthttp.RequestBuilder) (*http.Response, error) {
	if c.requester != nil {
		return c.requester.Do(ctx, build)
	}
	return resilienthttp.New(c.httpClient, resilienthttp.Policy{}).Do(ctx, build)
}

func parseRSS(body []byte) ([]feedEntry, error) {
	var doc rssDocument
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("decode rss feed: %w", err)
	}
	out := make([]feedEntry, 0, len(doc.Channel.Items))
	for _, item := range doc.Channel.Items {
		out = append(out, feedEntry{
			ID:          strings.TrimSpace(item.GUID),
			Title:       collapseWhitespace(item.Title),
			Summary:     stripHTML(item.Description),
			Link:        strings.TrimSpace(item.Link),
			PublishedAt: parseTime(item.PubDate),
			Tags:        dedupe(append([]string{}, item.Categories...)),
			Links:       extractURLs(item.Description),
		})
	}
	return out, nil
}

func parseAtom(body []byte) ([]feedEntry, error) {
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("decode atom feed: %w", err)
	}
	out := make([]feedEntry, 0, len(feed.Entries))
	for _, entry := range feed.Entries {
		link := ""
		for _, candidate := range entry.Links {
			if strings.EqualFold(strings.TrimSpace(candidate.Rel), "alternate") || strings.TrimSpace(candidate.Rel) == "" {
				link = strings.TrimSpace(candidate.Href)
				break
			}
		}
		summary := firstNonEmpty(entry.Summary, entry.Content)
		out = append(out, feedEntry{
			ID:          strings.TrimSpace(entry.ID),
			Title:       collapseWhitespace(entry.Title),
			Summary:     stripHTML(summary),
			Link:        link,
			PublishedAt: parseTime(firstNonEmpty(entry.Published, entry.Updated)),
			UpdatedAt:   parseTime(entry.Updated),
			Tags:        atomCategoryTerms(entry.Categories),
			Links:       extractURLs(summary),
		})
	}
	return out, nil
}

func (c *Client) parseSitemap(ctx context.Context, entry catalogEntry, rawURL string, depth int) ([]feedEntry, error) {
	if depth > 2 {
		return nil, fmt.Errorf("sitemap recursion too deep")
	}
	body, err := c.fetchBody(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	var index sitemapIndex
	if err := xml.Unmarshal(body, &index); err == nil && len(index.Sitemaps) > 0 {
		out := make([]feedEntry, 0)
		for _, sitemap := range index.Sitemaps {
			childEntries, err := c.parseSitemap(ctx, entry, strings.TrimSpace(sitemap.Loc), depth+1)
			if err != nil {
				continue
			}
			out = append(out, childEntries...)
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	var set sitemapURLSet
	if err := xml.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("decode sitemap: %w", err)
	}
	out := make([]feedEntry, 0, len(set.URLs))
	for _, item := range set.URLs {
		link := strings.TrimSpace(item.Loc)
		if link == "" {
			continue
		}
		if entry.URLPrefix != "" && !strings.HasPrefix(link, entry.URLPrefix) {
			continue
		}
		lastMod := parseTime(strings.TrimSpace(item.LastMod))
		out = append(out, feedEntry{
			ID:          link,
			Title:       titleFromURL(link),
			Link:        link,
			PublishedAt: lastMod,
			UpdatedAt:   lastMod,
		})
	}
	return out, nil
}

func (c *Client) enrichSitemapEntry(ctx context.Context, entry feedEntry) (feedEntry, error) {
	if strings.TrimSpace(entry.Link) == "" {
		return entry, nil
	}
	body, err := c.fetchBody(ctx, entry.Link)
	if err != nil {
		return feedEntry{}, err
	}
	bodyText := string(body)
	meta := metaAttributes(bodyText)
	title := firstNonEmpty(
		meta["og:title"],
		meta["twitter:title"],
		meta["title"],
		extractTitleTag(bodyText),
		entry.Title,
	)
	summary := firstNonEmpty(
		meta["description"],
		meta["og:description"],
		meta["twitter:description"],
		entry.Summary,
	)
	return feedEntry{
		ID:          entry.ID,
		Title:       collapseWhitespace(title),
		Summary:     collapseWhitespace(summary),
		Link:        entry.Link,
		PublishedAt: firstNonNil(parseTime(meta["article:published_time"]), parseTime(meta["published_time"]), entry.PublishedAt),
		UpdatedAt:   firstNonNil(parseTime(meta["article:modified_time"]), parseTime(meta["og:updated_time"]), entry.UpdatedAt),
		Links:       extractURLs(bodyText),
	}, nil
}

func normalizeEntry(catalog catalogEntry, entry feedEntry, topicShard string) discoverysources.Item {
	linkGroups := groupLinks(append([]string{entry.Link}, entry.Links...))
	tags := dedupe(append([]string{}, catalog.DefaultTags...))
	tags = append(tags, entry.Tags...)
	if strings.TrimSpace(topicShard) != "" {
		tags = append(tags, strings.TrimSpace(topicShard))
	}
	if catalog.PublisherKind == "benchmark" {
		tags = append(tags, catalog.BenchmarkKeywords...)
	}

	metadata := map[string]any{
		"kind":             "blog_post",
		"publisher":        catalog.Publisher,
		"publisher_kind":   catalog.PublisherKind,
		"feed_kind":        string(catalog.FeedKind),
		"feed_url":         catalog.FeedURL,
		"project_links":    orderedAny(linkGroups.ProjectLinks),
		"benchmark_links":  orderedAny(linkGroups.BenchmarkLinks),
		"repo_links":       orderedAny(linkGroups.RepoLinks),
		"model_links":      orderedAny(linkGroups.ModelLinks),
		"paper_links":      orderedAny(linkGroups.PaperLinks),
		"referenced_links": orderedAny(linkGroups.All),
	}

	return discoverysources.Item{
		Kind:         "blog_post",
		Source:       "releasefeeds",
		ExternalID:   itemExternalID(catalog.Publisher, entry.ID, entry.Link, entry.Title),
		Title:        firstNonEmpty(entry.Title, titleFromURL(entry.Link)),
		Summary:      strings.TrimSpace(entry.Summary),
		CanonicalURL: strings.TrimSpace(entry.Link),
		PublishedAt:  firstNonNil(entry.PublishedAt, entry.UpdatedAt),
		UpdatedAt:    entry.UpdatedAt,
		Tags:         dedupe(tags),
		Metadata:     metadata,
	}
}

func groupLinks(urls []string) linkGroups {
	out := linkGroups{
		All:            make([]string, 0, len(urls)),
		ProjectLinks:   make([]string, 0),
		BenchmarkLinks: make([]string, 0),
		RepoLinks:      make([]string, 0),
		ModelLinks:     make([]string, 0),
		PaperLinks:     make([]string, 0),
	}
	seen := make(map[string]struct{}, len(urls))
	for _, value := range urls {
		value = cleanURL(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out.All = append(out.All, value)
		host := normalizedHost(value)
		switch {
		case strings.Contains(host, "github.com"):
			out.RepoLinks = append(out.RepoLinks, value)
		case strings.Contains(host, "huggingface.co"):
			out.ModelLinks = append(out.ModelLinks, value)
		case strings.Contains(host, "arxiv.org"), strings.Contains(host, "doi.org"), strings.Contains(host, "openreview.net"):
			out.PaperLinks = append(out.PaperLinks, value)
		case strings.Contains(host, "arena.ai"), strings.Contains(host, "lmarena.ai"), strings.Contains(host, "paperswithcode.com"), strings.Contains(host, "kaggle.com"):
			out.BenchmarkLinks = append(out.BenchmarkLinks, value)
		default:
			out.ProjectLinks = append(out.ProjectLinks, value)
		}
	}
	return out
}

type linkGroups struct {
	All            []string
	ProjectLinks   []string
	BenchmarkLinks []string
	RepoLinks      []string
	ModelLinks     []string
	PaperLinks     []string
}

func defaultCatalog() []catalogEntry {
	return []catalogEntry{
		{
			Publisher:     "OpenAI",
			PublisherKind: "lab",
			FeedURL:       "https://openai.com/news/rss.xml",
			FeedKind:      formatRSS,
			URLPrefix:     "https://openai.com/",
			DefaultTags:   []string{"openai", "lab", "release"},
		},
		{
			Publisher:     "Anthropic",
			PublisherKind: "lab",
			FeedURL:       "https://www.anthropic.com/sitemap.xml",
			FeedKind:      formatSitemap,
			URLPrefix:     "https://www.anthropic.com/news/",
			DefaultTags:   []string{"anthropic", "lab", "release"},
		},
		{
			Publisher:     "Google DeepMind",
			PublisherKind: "lab",
			FeedURL:       "https://deepmind.google/blog/rss.xml",
			FeedKind:      formatRSS,
			URLPrefix:     "https://deepmind.google/blog/",
			DefaultTags:   []string{"google_deepmind", "lab", "research"},
		},
		{
			Publisher:     "Hugging Face",
			PublisherKind: "framework",
			FeedURL:       "https://huggingface.co/blog/feed.xml",
			FeedKind:      formatRSS,
			URLPrefix:     "https://huggingface.co/blog/",
			DefaultTags:   []string{"hugging_face", "framework", "open_source"},
		},
		{
			Publisher:     "PyTorch",
			PublisherKind: "framework",
			FeedURL:       "https://pytorch.org/feed/",
			FeedKind:      formatRSS,
			URLPrefix:     "https://pytorch.org/",
			DefaultTags:   []string{"pytorch", "framework", "open_source"},
		},
		{
			Publisher:     "vLLM",
			PublisherKind: "framework",
			FeedURL:       "https://github.com/vllm-project/vllm/releases.atom",
			FeedKind:      formatAtom,
			URLPrefix:     "https://github.com/vllm-project/vllm/releases/",
			DefaultTags:   []string{"vllm", "framework", "open_source"},
		},
		{
			Publisher:         "LM Arena",
			PublisherKind:     "benchmark",
			FeedURL:           "https://news.lmarena.ai/sitemap.xml",
			FeedKind:          formatSitemap,
			URLPrefix:         "https://arena.ai/blog/",
			DefaultTags:       []string{"lm_arena", "benchmark", "evaluation"},
			BenchmarkKeywords: []string{"leaderboard", "arena", "benchmark"},
		},
	}
}

func itemExternalID(publisher, rawID, link, title string) string {
	best := firstNonEmpty(rawID, link, title, publisher)
	sum := sha256.Sum256([]byte(best))
	return hex.EncodeToString(sum[:12])
}

func queryTerms(query string) []string {
	rawTerms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	out := make([]string, 0, len(rawTerms))
	for _, term := range rawTerms {
		term = strings.Trim(term, ".,:;!?()[]{}\"'")
		if len(term) < 3 {
			continue
		}
		out = append(out, term)
	}
	return dedupe(out)
}

func matchesTerms(item discoverysources.Item, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Title,
		item.Summary,
		strings.Join(item.Tags, " "),
		stringMetadata(item.Metadata, "publisher"),
		strings.Join(stringSliceMetadata(item.Metadata, "benchmark_links"), " "),
		strings.Join(stringSliceMetadata(item.Metadata, "repo_links"), " "),
		strings.Join(stringSliceMetadata(item.Metadata, "paper_links"), " "),
		strings.Join(stringSliceMetadata(item.Metadata, "model_links"), " "),
	}, " "))
	for _, term := range terms {
		if strings.Contains(haystack, term) {
			return true
		}
	}
	return false
}

func atomCategoryTerms(categories []atomCategory) []string {
	out := make([]string, 0, len(categories))
	for _, category := range categories {
		term := strings.TrimSpace(category.Term)
		if term != "" {
			out = append(out, term)
		}
	}
	return dedupe(out)
}

func extractTitleTag(body string) string {
	matches := titleTagPattern.FindStringSubmatch(body)
	if len(matches) < 2 {
		return ""
	}
	return collapseWhitespace(html.UnescapeString(matches[1]))
}

func metaAttributes(body string) map[string]string {
	out := map[string]string{}
	for _, tag := range metaTagPattern.FindAllString(body, -1) {
		attrs := map[string]string{}
		for _, match := range attrPattern.FindAllStringSubmatch(tag, -1) {
			if len(match) < 3 {
				continue
			}
			attrs[strings.ToLower(strings.TrimSpace(match[1]))] = collapseWhitespace(html.UnescapeString(match[2]))
		}
		key := firstNonEmpty(attrs["name"], attrs["property"])
		value := strings.TrimSpace(attrs["content"])
		if key == "" || value == "" {
			continue
		}
		out[strings.ToLower(key)] = value
	}
	if title := extractTitleTag(body); title != "" {
		out["title"] = title
	}
	return out
}

func stripHTML(value string) string {
	value = htmlTagPattern.ReplaceAllString(value, " ")
	value = html.UnescapeString(value)
	return collapseWhitespace(value)
}

func extractURLs(value string) []string {
	matches := urlPattern.FindAllString(value, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if cleaned := cleanURL(match); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return dedupe(out)
}

func cleanURL(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, ".")
	value = strings.TrimSuffix(value, ",")
	value = strings.TrimSuffix(value, ")")
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.String()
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

func orderedAny(values []string) []any {
	values = dedupe(values)
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func titleFromURL(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	parts := strings.FieldsFunc(strings.Trim(parsed.Path, "/"), func(r rune) bool {
		return r == '/' || r == '-' || r == '_'
	})
	if len(parts) == 0 {
		return strings.TrimSpace(parsed.Host)
	}
	for i, part := range parts {
		parts[i] = strings.Title(strings.ToLower(part))
	}
	return strings.Join(parts, " ")
}

func parseTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339,
		time.RFC1123Z,
		time.RFC1123,
		"Mon, 02 Jan 2006 15:04:05 MST",
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z",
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

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func firstNonNil(values ...*time.Time) *time.Time {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func itemTime(item discoverysources.Item) time.Time {
	return derefTime(firstNonNil(item.PublishedAt, item.UpdatedAt))
}

func feedEntryTime(entry feedEntry) time.Time {
	return derefTime(firstNonNil(entry.PublishedAt, entry.UpdatedAt))
}

func derefTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.UTC()
}

func dedupeKey(item discoverysources.Item) string {
	key := firstNonEmpty(item.CanonicalURL, item.ExternalID, item.Title)
	return strings.ToLower(strings.TrimSpace(key))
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

func mergeFeedEntry(base feedEntry, enriched feedEntry) feedEntry {
	return feedEntry{
		ID:          firstNonEmpty(base.ID, enriched.ID),
		Title:       firstNonEmpty(enriched.Title, base.Title),
		Summary:     firstNonEmpty(enriched.Summary, base.Summary),
		Link:        firstNonEmpty(base.Link, enriched.Link),
		PublishedAt: firstNonNil(enriched.PublishedAt, base.PublishedAt),
		UpdatedAt:   firstNonNil(enriched.UpdatedAt, base.UpdatedAt),
		Tags:        dedupe(append([]string{}, base.Tags...)),
		Links:       dedupe(append(append([]string{}, base.Links...), enriched.Links...)),
	}
}

func normalizedHost(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(parsed.Host, "www."))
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

func stringSliceMetadata(metadata map[string]any, key string) []string {
	value, ok := metadata[key]
	if !ok {
		return nil
	}
	switch typed := value.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, entry := range typed {
			if str, ok := entry.(string); ok {
				out = append(out, str)
			}
		}
		return out
	case []string:
		return typed
	default:
		return nil
	}
}

func (c *Client) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]any{
		"name":    c.Name(),
		"catalog": len(c.catalog),
	})
}

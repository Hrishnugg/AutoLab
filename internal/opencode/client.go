package opencode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	sdk "github.com/sst/opencode-sdk-go"
	"github.com/sst/opencode-sdk-go/option"
	"github.com/sst/opencode-sdk-go/packages/ssestream"
)

type ClientConfig struct {
	BaseURL  string
	Username string
	Password string
	HTTP     *http.Client
}

type Client struct {
	sdk    *sdk.Client
	stream *sdk.Client
}

type Session struct {
	ID        string
	Directory string
	ProjectID string
	Title     string
	Version   string
}

type CreateSessionInput struct {
	Directory string
	Title     string
	ParentID  string
}

type ModelRef struct {
	ProviderID string
	ModelID    string
}

type PromptInput struct {
	Directory string
	Agent     string
	Model     *ModelRef
	Text      string
	System    string
	NoReply   bool
	Tools     map[string]bool
}

type Event struct {
	Type       string          `json:"type"`
	Properties json.RawMessage `json:"properties,omitempty"`
}

type EventStream struct {
	stream *ssestream.Stream[sdk.EventListResponse]
}

type basicAuthTransport struct {
	base     http.RoundTripper
	username string
	password string
}

func (t basicAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	clone := req.Clone(req.Context())
	clone.Header = req.Header.Clone()
	if t.username != "" || t.password != "" {
		clone.SetBasicAuth(t.username, t.password)
	}
	return base.RoundTrip(clone)
}

func NewClient(cfg ClientConfig) *Client {
	httpClient := cfg.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Minute}
	}

	requestHTTP := *httpClient
	requestHTTP.Transport = basicAuthTransport{
		base:     httpClient.Transport,
		username: strings.TrimSpace(cfg.Username),
		password: cfg.Password,
	}
	streamHTTP := requestHTTP
	streamHTTP.Timeout = 0

	opts := []option.RequestOption{
		option.WithBaseURL(strings.TrimRight(cfg.BaseURL, "/")),
		option.WithHTTPClient(&requestHTTP),
	}
	streamOpts := []option.RequestOption{
		option.WithBaseURL(strings.TrimRight(cfg.BaseURL, "/")),
		option.WithHTTPClient(&streamHTTP),
	}
	return &Client{
		sdk:    sdk.NewClient(opts...),
		stream: sdk.NewClient(streamOpts...),
	}
}

func (c *Client) CreateSession(ctx context.Context, in CreateSessionInput) (Session, error) {
	params := sdk.SessionNewParams{
		Directory: sdk.F(normalizeDirectory(in.Directory)),
		Title:     sdk.F(strings.TrimSpace(in.Title)),
	}
	if parentID := strings.TrimSpace(in.ParentID); parentID != "" {
		params.ParentID = sdk.F(parentID)
	}
	res, err := c.sdk.Session.New(ctx, params)
	if err != nil {
		return Session{}, fmt.Errorf("create opencode session: %w", err)
	}
	if res == nil {
		return Session{}, fmt.Errorf("create opencode session: empty response")
	}
	return Session{
		ID:        res.ID,
		Directory: res.Directory,
		ProjectID: res.ProjectID,
		Title:     res.Title,
		Version:   res.Version,
	}, nil
}

func (c *Client) Prompt(ctx context.Context, sessionID string, in PromptInput) error {
	parts := []sdk.SessionPromptParamsPartUnion{
		sdk.SessionPromptParamsPart{
			Type: sdk.F(sdk.SessionPromptParamsPartsTypeText),
			Text: sdk.F(in.Text),
		},
	}
	params := sdk.SessionPromptParams{
		Parts:     sdk.F(parts),
		Directory: sdk.F(normalizeDirectory(in.Directory)),
		Agent:     sdk.F(strings.TrimSpace(in.Agent)),
		NoReply:   sdk.F(in.NoReply),
		System:    sdk.F(strings.TrimSpace(in.System)),
		Tools:     sdk.F(in.Tools),
	}
	if in.Model != nil {
		params.Model = sdk.F(sdk.SessionPromptParamsModel{
			ProviderID: sdk.F(strings.TrimSpace(in.Model.ProviderID)),
			ModelID:    sdk.F(strings.TrimSpace(in.Model.ModelID)),
		})
	}
	if _, err := c.sdk.Session.Prompt(ctx, strings.TrimSpace(sessionID), params); err != nil {
		return fmt.Errorf("prompt opencode session: %w", err)
	}
	return nil
}

func (c *Client) Abort(ctx context.Context, sessionID, directory string) error {
	if _, err := c.sdk.Session.Abort(ctx, strings.TrimSpace(sessionID), sdk.SessionAbortParams{
		Directory: sdk.F(normalizeDirectory(directory)),
	}); err != nil {
		return fmt.Errorf("abort opencode session: %w", err)
	}
	return nil
}

func (c *Client) Subscribe(ctx context.Context, directory string) (*EventStream, error) {
	streamClient := c.stream
	if streamClient == nil {
		streamClient = c.sdk
	}
	stream := streamClient.Event.ListStreaming(ctx, sdk.EventListParams{
		Directory: sdk.F(normalizeDirectory(directory)),
	})
	if err := stream.Err(); err != nil {
		return nil, fmt.Errorf("subscribe opencode events: %w", err)
	}
	return &EventStream{stream: stream}, nil
}

func normalizeDirectory(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	normalized := filepath.Clean(dir)
	if abs, err := filepath.Abs(normalized); err == nil {
		normalized = abs
	}
	if resolved, err := filepath.EvalSymlinks(normalized); err == nil && strings.TrimSpace(resolved) != "" {
		normalized = resolved
	}
	return normalized
}

func (s *EventStream) Next() bool {
	return s != nil && s.stream != nil && s.stream.Next()
}

func (s *EventStream) Current() Event {
	if s == nil || s.stream == nil {
		return Event{}
	}
	current := s.stream.Current()
	properties, err := json.Marshal(current.Properties)
	if err != nil {
		properties = []byte(`{}`)
	}
	return Event{
		Type:       string(current.Type),
		Properties: properties,
	}
}

func (s *EventStream) Err() error {
	if s == nil || s.stream == nil {
		return nil
	}
	return s.stream.Err()
}

func (s *EventStream) Close() error {
	if s == nil || s.stream == nil {
		return nil
	}
	return s.stream.Close()
}

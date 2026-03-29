package discoverysources

import (
	"context"
	"errors"
	"time"
)

var ErrNotImplemented = errors.New("discovery source not implemented")

// Source defines a pluggable discovery adapter.
type Source interface {
	Name() string
	Discover(context.Context, DiscoverRequest) (DiscoverResult, error)
}

type DiscoverRequest struct {
	Query               string
	Topics              []string
	Source              string
	TopicShard          string
	RunMode             string
	AuthProfile         string
	AllowlistProfile    string
	SearchEngine        string
	MaxPages            int
	MaxResults          int
	Since               *time.Time
	Until               *time.Time
	DisableDefaultSince bool
}

type DiscoverResult struct {
	Source     string
	TopicShard string
	RunMode    string
	Query      string
	Items      []Item
}

type DiscoveryTask struct {
	Source           string     `json:"source"`
	TopicShard       string     `json:"topic_shard"`
	Query            string     `json:"query"`
	MaxResults       int        `json:"max_results"`
	Since            *time.Time `json:"since,omitempty"`
	RunMode          string     `json:"run_mode"`
	AuthProfile      string     `json:"auth_profile,omitempty"`
	AllowlistProfile string     `json:"allowlist_profile,omitempty"`
	SearchEngine     string     `json:"search_engine,omitempty"`
	MaxPages         int        `json:"max_pages,omitempty"`
}

type Item struct {
	Kind         string         `json:"kind"`
	Source       string         `json:"source"`
	ExternalID   string         `json:"external_id"`
	Title        string         `json:"title"`
	Summary      string         `json:"summary"`
	CanonicalURL string         `json:"canonical_url"`
	PDFURL       string         `json:"pdf_url"`
	PublishedAt  *time.Time     `json:"published_at,omitempty"`
	UpdatedAt    *time.Time     `json:"updated_at,omitempty"`
	Authors      []string       `json:"authors,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
}

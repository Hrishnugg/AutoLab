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
	Kind         string
	Source       string
	ExternalID   string
	Title        string
	Summary      string
	CanonicalURL string
	PDFURL       string
	PublishedAt  *time.Time
	UpdatedAt    *time.Time
	Authors      []string
	Tags         []string
	Metadata     map[string]any
}

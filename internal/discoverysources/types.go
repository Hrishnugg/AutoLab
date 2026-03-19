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
	Query              string
	Topics             []string
	MaxResults         int
	Since              *time.Time
	DisableDefaultSince bool
}

type DiscoverResult struct {
	Source string
	Items  []Item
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

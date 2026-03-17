package huggingface

import (
	"context"
	"strings"
	"time"

	"github.com/Hrishnugg/AutoLab/internal/discoverysources"
)

const defaultBaseURL = "https://huggingface.co/api/papers"

type Client struct {
	baseURL string
	timeout time.Duration
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	return &Client{
		baseURL: baseURL,
		timeout: timeout,
	}
}

func (c *Client) Name() string {
	return "huggingface"
}

func (c *Client) Discover(context.Context, discoverysources.DiscoverRequest) (discoverysources.DiscoverResult, error) {
	return discoverysources.DiscoverResult{
		Source: c.Name(),
		Items:  nil,
	}, discoverysources.ErrNotImplemented
}

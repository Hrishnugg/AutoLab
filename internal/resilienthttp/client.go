package resilienthttp

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type RequestBuilder func(context.Context) (*http.Request, error)

type Policy struct {
	MaxAttempts   int
	BaseDelay     time.Duration
	MaxDelay      time.Duration
	MinInterval   time.Duration
	RetryStatuses map[int]bool
	Sleep         func(context.Context, time.Duration) error
	Now           func() time.Time
}

type Client struct {
	httpClient *http.Client
	policy     Policy

	mu          sync.Mutex
	nextRequest time.Time
}

func New(httpClient *http.Client, policy Policy) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		httpClient: httpClient,
		policy:     normalizePolicy(policy),
	}
}

func DefaultPolicy() Policy {
	return Policy{
		MaxAttempts: 3,
		BaseDelay:   500 * time.Millisecond,
		MaxDelay:    10 * time.Second,
		RetryStatuses: map[int]bool{
			http.StatusRequestTimeout:      true,
			http.StatusTooEarly:            true,
			http.StatusTooManyRequests:     true,
			http.StatusInternalServerError: true,
			http.StatusBadGateway:          true,
			http.StatusServiceUnavailable:  true,
			http.StatusGatewayTimeout:      true,
		},
	}
}

func (c *Client) Do(ctx context.Context, build RequestBuilder) (*http.Response, error) {
	if c == nil {
		c = New(nil, Policy{})
	}
	if build == nil {
		return nil, fmt.Errorf("request builder is required")
	}
	if err := c.waitForTurn(ctx); err != nil {
		return nil, err
	}

	policy := c.policy
	var lastErr error
	for attempt := 1; attempt <= policy.MaxAttempts; attempt++ {
		req, err := build(ctx)
		if err != nil {
			return nil, err
		}
		if req == nil {
			return nil, fmt.Errorf("request builder returned nil request")
		}

		resp, err := c.httpClient.Do(req)
		if err == nil && !policy.RetryStatuses[resp.StatusCode] {
			return resp, nil
		}
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		if attempt == policy.MaxAttempts {
			if err != nil {
				return nil, err
			}
			return resp, nil
		}

		delay := retryDelay(policy, attempt, resp)
		if resp != nil && resp.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32*1024))
			_ = resp.Body.Close()
		}
		if sleepErr := policy.Sleep(ctx, delay); sleepErr != nil {
			return nil, sleepErr
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("request failed without response")
}

func (c *Client) waitForTurn(ctx context.Context) error {
	if c.policy.MinInterval <= 0 {
		return nil
	}

	now := c.policy.Now()
	c.mu.Lock()
	wait := time.Duration(0)
	if c.nextRequest.After(now) {
		wait = c.nextRequest.Sub(now)
		c.nextRequest = c.nextRequest.Add(c.policy.MinInterval)
	} else {
		c.nextRequest = now.Add(c.policy.MinInterval)
	}
	c.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	return c.policy.Sleep(ctx, wait)
}

func normalizePolicy(policy Policy) Policy {
	defaults := DefaultPolicy()
	if policy.MaxAttempts <= 0 {
		policy.MaxAttempts = defaults.MaxAttempts
	}
	if policy.BaseDelay <= 0 {
		policy.BaseDelay = defaults.BaseDelay
	}
	if policy.MaxDelay <= 0 {
		policy.MaxDelay = defaults.MaxDelay
	}
	if policy.RetryStatuses == nil {
		policy.RetryStatuses = defaults.RetryStatuses
	}
	if policy.Sleep == nil {
		policy.Sleep = sleepContext
	}
	if policy.Now == nil {
		policy.Now = time.Now
	}
	return policy
}

func retryDelay(policy Policy, attempt int, resp *http.Response) time.Duration {
	if resp != nil {
		if retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"), policy.Now()); retryAfter > 0 {
			return capDelay(retryAfter, policy.MaxDelay)
		}
	}

	delay := policy.BaseDelay
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= policy.MaxDelay {
			delay = policy.MaxDelay
			break
		}
	}
	return withJitter(capDelay(delay, policy.MaxDelay))
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	when, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	delay := when.Sub(now)
	if delay < 0 {
		return 0
	}
	return delay
}

func capDelay(delay, max time.Duration) time.Duration {
	if max > 0 && delay > max {
		return max
	}
	return delay
}

func withJitter(delay time.Duration) time.Duration {
	if delay <= 0 {
		return 0
	}
	span := int64(delay / 5)
	if span <= 0 {
		return delay
	}
	return delay - time.Duration(span) + time.Duration(rand.Int63n(span*2+1))
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

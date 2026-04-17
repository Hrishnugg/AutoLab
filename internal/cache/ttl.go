// Package cache provides small in-process caching primitives. These are
// deliberately simple — if we need distributed caching we'll reach for a
// proper store. For now, the use case is de-duplicating expensive read-only
// aggregations (like the dashboard overview query) across operator tabs.
package cache

import (
	"context"
	"sync"
	"time"
)

// SingleValue holds one cached value with a TTL and coalesces concurrent
// loaders so only one in-flight work unit runs during a miss.
type SingleValue[T any] struct {
	ttl time.Duration

	mu       sync.Mutex
	value    T
	fetched  time.Time
	inflight chan struct{}
	loadErr  error
}

// NewSingleValue constructs a cache with the given TTL. A zero or negative
// TTL disables caching (every Get calls the loader).
func NewSingleValue[T any](ttl time.Duration) *SingleValue[T] {
	return &SingleValue[T]{ttl: ttl}
}

// Get returns the cached value if it's still fresh, otherwise runs the
// loader. Concurrent callers share the result of a single loader invocation.
func (c *SingleValue[T]) Get(ctx context.Context, load func(context.Context) (T, error)) (T, error) {
	c.mu.Lock()
	if c.ttl > 0 && !c.fetched.IsZero() && time.Since(c.fetched) < c.ttl {
		value := c.value
		c.mu.Unlock()
		return value, nil
	}
	if c.inflight != nil {
		wait := c.inflight
		c.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.value, c.loadErr
	}
	ch := make(chan struct{})
	c.inflight = ch
	c.mu.Unlock()

	value, err := load(ctx)

	c.mu.Lock()
	c.loadErr = err
	if err == nil {
		c.value = value
		c.fetched = time.Now()
	}
	c.inflight = nil
	close(ch)
	c.mu.Unlock()

	return value, err
}

// Invalidate clears the cached value so the next Get reloads from source.
func (c *SingleValue[T]) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero T
	c.value = zero
	c.fetched = time.Time{}
}

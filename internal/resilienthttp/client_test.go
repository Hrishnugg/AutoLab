package resilienthttp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientRetriesRetryableStatus(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("slow down"))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	var sleeps []time.Duration
	client := New(server.Client(), Policy{
		MaxAttempts: 3,
		BaseDelay:   time.Millisecond,
		MaxDelay:    time.Millisecond,
		Sleep: func(_ context.Context, delay time.Duration) error {
			sleeps = append(sleeps, delay)
			return nil
		},
	})

	resp, err := client.Do(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	})
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK || attempts != 2 {
		t.Fatalf("expected retry then success, status=%d attempts=%d", resp.StatusCode, attempts)
	}
	if len(sleeps) != 1 {
		t.Fatalf("expected one retry sleep, got %#v", sleeps)
	}
}

func TestClientHonorsRetryAfter(t *testing.T) {
	attempts := 0
	now := time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		if attempts == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	var sleeps []time.Duration
	client := New(server.Client(), Policy{
		MaxAttempts: 2,
		BaseDelay:   time.Millisecond,
		MaxDelay:    5 * time.Second,
		Now: func() time.Time {
			return now
		},
		Sleep: func(_ context.Context, delay time.Duration) error {
			sleeps = append(sleeps, delay)
			return nil
		},
	})

	resp, err := client.Do(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	})
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	defer resp.Body.Close()

	if len(sleeps) != 1 || sleeps[0] != 2*time.Second {
		t.Fatalf("expected Retry-After sleep 2s, got %#v", sleeps)
	}
}

func TestClientDoesNotRetryNonRetryableStatus(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts++
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	client := New(server.Client(), Policy{MaxAttempts: 3})
	resp, err := client.Do(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	})
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	defer resp.Body.Close()

	if attempts != 1 || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected one non-retryable request, status=%d attempts=%d", resp.StatusCode, attempts)
	}
}

func TestClientSpacesTopLevelRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	now := time.Date(2026, 6, 8, 12, 0, 0, 0, time.UTC)
	var sleeps []time.Duration
	client := New(server.Client(), Policy{
		MinInterval: time.Second,
		Now: func() time.Time {
			return now
		},
		Sleep: func(_ context.Context, delay time.Duration) error {
			sleeps = append(sleeps, delay)
			now = now.Add(delay)
			return nil
		},
	})

	for i := 0; i < 2; i++ {
		resp, err := client.Do(context.Background(), func(ctx context.Context) (*http.Request, error) {
			return http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
		})
		if err != nil {
			t.Fatalf("Do %d returned error: %v", i, err)
		}
		_ = resp.Body.Close()
	}

	if len(sleeps) != 1 || sleeps[0] != time.Second {
		t.Fatalf("expected one 1s rate-limit sleep, got %#v", sleeps)
	}
}

func TestClientRetriesTransportError(t *testing.T) {
	attempts := 0
	client := New(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return nil, fmt.Errorf("temporary network failure")
		}
		return http.DefaultTransport.RoundTrip(req)
	})}, Policy{
		MaxAttempts: 2,
		BaseDelay:   time.Millisecond,
		MaxDelay:    time.Millisecond,
		Sleep: func(context.Context, time.Duration) error {
			return nil
		},
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	resp, err := client.Do(context.Background(), func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	})
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	defer resp.Body.Close()

	if attempts != 2 || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected transport retry then success, status=%d attempts=%d", resp.StatusCode, attempts)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

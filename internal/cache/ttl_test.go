package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSingleValueCachesWithinTTL(t *testing.T) {
	c := NewSingleValue[int](50 * time.Millisecond)
	var calls int32

	load := func(ctx context.Context) (int, error) {
		atomic.AddInt32(&calls, 1)
		return 42, nil
	}

	for i := 0; i < 5; i++ {
		got, err := c.Get(context.Background(), load)
		if err != nil || got != 42 {
			t.Fatalf("unexpected result: got=%d err=%v", got, err)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected 1 loader call within TTL, got %d", got)
	}
}

func TestSingleValueRefreshesAfterTTL(t *testing.T) {
	c := NewSingleValue[int](20 * time.Millisecond)
	var calls int32

	load := func(ctx context.Context) (int, error) {
		atomic.AddInt32(&calls, 1)
		return int(atomic.LoadInt32(&calls)), nil
	}

	if _, err := c.Get(context.Background(), load); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	got, err := c.Get(context.Background(), load)
	if err != nil {
		t.Fatal(err)
	}
	if got != 2 {
		t.Fatalf("expected refreshed value 2, got %d", got)
	}
}

func TestSingleValueCoalescesConcurrentMisses(t *testing.T) {
	c := NewSingleValue[int](time.Second)
	var calls int32
	ready := make(chan struct{})

	load := func(ctx context.Context) (int, error) {
		atomic.AddInt32(&calls, 1)
		<-ready
		return 7, nil
	}

	var wg sync.WaitGroup
	results := make([]int, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			v, err := c.Get(context.Background(), load)
			if err != nil {
				t.Errorf("get %d: %v", idx, err)
			}
			results[idx] = v
		}(i)
	}

	// Give goroutines time to line up behind the in-flight loader.
	time.Sleep(20 * time.Millisecond)
	close(ready)
	wg.Wait()

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("expected loader invoked once, got %d", got)
	}
	for i, v := range results {
		if v != 7 {
			t.Fatalf("goroutine %d got %d, want 7", i, v)
		}
	}
}

func TestSingleValueSurfacesLoaderError(t *testing.T) {
	c := NewSingleValue[int](time.Second)
	want := errors.New("boom")
	_, err := c.Get(context.Background(), func(ctx context.Context) (int, error) {
		return 0, want
	})
	if !errors.Is(err, want) {
		t.Fatalf("expected loader error to surface, got %v", err)
	}
}

func TestSingleValueInvalidate(t *testing.T) {
	c := NewSingleValue[int](time.Minute)
	var calls int32

	load := func(ctx context.Context) (int, error) {
		atomic.AddInt32(&calls, 1)
		return 1, nil
	}

	_, _ = c.Get(context.Background(), load)
	c.Invalidate()
	_, _ = c.Get(context.Background(), load)

	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 loader calls after invalidate, got %d", got)
	}
}

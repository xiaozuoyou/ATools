package async

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for async event")
		var zero T
		return zero
	}
}

func TestConcurrencyBounds(t *testing.T) {
	cases := map[int]int{
		-1: 1,
		0:  1,
		1:  1,
		2:  1,
		3:  2,
		4:  2,
		6:  4,
		8:  5,
		16: 5,
		64: 5,
	}
	for cpus, want := range cases {
		if got := Concurrency(cpus); got != want {
			t.Errorf("Concurrency(%d) = %d, want %d", cpus, got, want)
		}
	}
	if got := DefaultConcurrency(); got < MinConcurrency || got > MaxConcurrency {
		t.Fatalf("DefaultConcurrency() = %d, out of [%d, %d]", got, MinConcurrency, MaxConcurrency)
	}
	if got := NewPool(0).Limit(); got != MinConcurrency {
		t.Fatalf("NewPool(0).Limit() = %d, want %d", got, MinConcurrency)
	}
	if got := NewPool(99).Limit(); got != MaxConcurrency {
		t.Fatalf("NewPool(99).Limit() = %d, want %d", got, MaxConcurrency)
	}
}

func TestPoolRunBatchSharedLimitAndStaleCallbackGuard(t *testing.T) {
	pool := NewPool(99) // clamped to 5
	started := make(chan struct{}, 12)
	release := make(chan struct{})
	var active, peak atomic.Int32

	posted := make(chan func(), 12)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	for range 2 {
		RunBatch(pool, ctx, make([]int, 6),
			func(ctx context.Context, idx int, _ int) int {
				cur := active.Add(1)
				defer active.Add(-1)
				for prev := peak.Load(); prev < cur; prev = peak.Load() {
					if peak.CompareAndSwap(prev, cur) {
						break
					}
				}
				started <- struct{}{}
				<-release
				return idx
			},
			func(fn func()) { posted <- fn },
			func(int, int) { t.Fatal("stale callback applied after cancel") },
		)
	}

	for range MaxConcurrency {
		receive(t, started)
	}
	close(release)
	callbacks := make([]func(), 0, 12)
	for range 12 {
		callbacks = append(callbacks, receive(t, posted))
	}
	if peak.Load() != MaxConcurrency {
		t.Fatalf("peak concurrency = %d, want %d", peak.Load(), MaxConcurrency)
	}

	cancel()
	for _, fn := range callbacks {
		fn()
	}
}

func TestPoolRunBatchOutOfOrderPreservesIndex(t *testing.T) {
	pool := NewPool(2)
	gates := []chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	done := make(chan [2]int, 3)

	RunBatch(pool, t.Context(), []string{"a", "b", "c"},
		func(ctx context.Context, idx int, s string) int {
			<-gates[idx]
			return len(s)*10 + idx
		},
		nil,
		func(idx, res int) { done <- [2]int{idx, res} },
	)

	close(gates[1])
	first := receive(t, done)
	if first != [2]int{1, 11} {
		t.Fatalf("first completed = %v, want [1 11]", first)
	}
	close(gates[2])
	close(gates[0])
	got := [][2]int{first, receive(t, done), receive(t, done)}
	if !slices.Contains(got, [2]int{0, 10}) || !slices.Contains(got, [2]int{2, 12}) {
		t.Fatalf("unexpected completions: %v", got)
	}
}

func TestPoolMapOrderConcurrencyAndCancel(t *testing.T) {
	pool := NewPool(3)
	inputs := []int{1, 2, 3, 4, 5, 6, 7}
	got, err := Map(pool, t.Context(), inputs, func(ctx context.Context, idx, v int) int {
		return v * 10
	})
	if err != nil {
		t.Fatalf("Map failed: %v", err)
	}
	want := []int{10, 20, 30, 40, 50, 60, 70}
	if !slices.Equal(got, want) {
		t.Fatalf("Map = %v, want %v", got, want)
	}

	// Cancellation stops scheduling remaining items and returns context.Canceled.
	ctx, cancel := context.WithCancel(t.Context())
	var ran atomic.Int32
	started := make(chan struct{}, 2)
	res, err := Map(NewPool(1), ctx, []int{1, 2, 3, 4}, func(ctx context.Context, idx, v int) int {
		ran.Add(1)
		started <- struct{}{}
		cancel()
		<-ctx.Done()
		return v
	})
	if !errors.Is(err, context.Canceled) || res != nil {
		t.Fatalf("canceled Map = (%v, %v), want (nil, context.Canceled)", res, err)
	}
	if ran.Load() != 1 {
		t.Fatalf("expected only 1 worker to run before cancel, ran=%d", ran.Load())
	}
}

func TestRunnerLatestWinsAndClose(t *testing.T) {
	r := NewRunner(t.Context())
	firstStarted := make(chan context.Context, 1)
	firstRelease := make(chan struct{})
	posted := make(chan func(), 4)
	var applied []string

	Run(r, func(ctx context.Context) string {
		firstStarted <- ctx
		<-firstRelease
		return "first"
	}, func(fn func()) { posted <- fn }, func(v string) {
		applied = append(applied, v)
	})

	firstCtx := receive(t, firstStarted)

	// Starting second task cancels first.
	Run(r, func(ctx context.Context) string {
		return "second"
	}, func(fn func()) { posted <- fn }, func(v string) {
		applied = append(applied, v)
	})

	receive(t, firstCtx.Done())
	close(firstRelease)

	// Drain posted callback from second task.
	fn := receive(t, posted)
	fn()
	if !slices.Equal(applied, []string{"second"}) {
		t.Fatalf("applied = %v, want [second]", applied)
	}

	// Posted callback queued before Cancel/Close is dropped.
	thirdDone := make(chan struct{})
	Run(r, func(ctx context.Context) string {
		defer close(thirdDone)
		return "third"
	}, func(fn func()) { posted <- fn }, func(v string) {
		applied = append(applied, v)
	})
	fn3 := receive(t, posted)
	receive(t, thirdDone)
	r.Close()
	fn3()
	if !r.Closed() {
		t.Fatal("expected runner closed")
	}
	if !slices.Equal(applied, []string{"second"}) {
		t.Fatalf("stale callback after Close ran: %v", applied)
	}

	// Run after Close is a no-op.
	Run(r, func(ctx context.Context) string {
		t.Fatal("work must not execute after Close")
		return ""
	}, nil, nil)
}

// Package async provides lightweight, dependency-free background task scheduling
// for ATools plugins: an adaptive bounded worker pool (1–5 concurrent workers)
// with context cancellation and stale UI callback protection, plus a single-slot
// latest-wins runner for cancellable UI operations.
package async

import (
	"context"
	"runtime"
	"sync"
)

const (
	// MinConcurrency is the lower bound for adaptive worker pools.
	MinConcurrency = 1
	// MaxConcurrency is the upper bound for adaptive worker pools.
	MaxConcurrency = 5
)

// Concurrency computes the bounded worker limit for the given CPU count:
// floor(cpus * 2 / 3), clamped to [MinConcurrency, MaxConcurrency].
func Concurrency(cpus int) int {
	return max(MinConcurrency, min(MaxConcurrency, cpus*2/3))
}

// DefaultConcurrency returns the adaptive worker limit for the current machine,
// taking the smaller of runtime.NumCPU() and runtime.GOMAXPROCS(0).
func DefaultConcurrency() int {
	return Concurrency(min(runtime.NumCPU(), runtime.GOMAXPROCS(0)))
}

// Pool limits concurrent background work across one or more batches via a shared
// bounded semaphore. A nil Pool falls back to an unbounded per-call pool of size 1
// or callers should construct one with DefaultPool / NewPool.
type Pool struct {
	slots chan struct{}
}

// DefaultPool creates a Pool sized with DefaultConcurrency().
func DefaultPool() *Pool {
	return NewPool(DefaultConcurrency())
}

// NewPool creates a Pool whose concurrency limit is clamped to [1, 5].
func NewPool(limit int) *Pool {
	return &Pool{slots: make(chan struct{}, max(MinConcurrency, min(MaxConcurrency, limit)))}
}

// Limit returns the maximum number of concurrent workers permitted by this pool.
func (p *Pool) Limit() int {
	if p == nil || cap(p.slots) == 0 {
		return MinConcurrency
	}
	return cap(p.slots)
}

func (p *Pool) acquire(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	if p == nil || cap(p.slots) == 0 {
		return true
	}
	select {
	case <-ctx.Done():
		return false
	case p.slots <- struct{}{}:
		if ctx.Err() != nil {
			<-p.slots
			return false
		}
		return true
	}
}

func (p *Pool) release() {
	if p != nil && cap(p.slots) > 0 {
		<-p.slots
	}
}

// RunBatch asynchronously executes work for each element of inputs, bounded by p.
// Each completed item is delivered via post (typically ui.Context.Post) to onDone
// with its original input index. If ctx is canceled before work starts, finishes,
// or before the posted callback runs, the stale callback is discarded.
func RunBatch[T any, R any](
	p *Pool,
	ctx context.Context,
	inputs []T,
	work func(context.Context, int, T) R,
	post func(func()),
	onDone func(int, R),
) {
	if len(inputs) == 0 || ctx.Err() != nil {
		return
	}
	if post == nil {
		post = func(fn func()) { fn() }
	}
	go func() {
		for index, input := range inputs {
			if !p.acquire(ctx) {
				return
			}
			go func(idx int, item T) {
				defer p.release()
				if ctx.Err() != nil {
					return
				}
				result := work(ctx, idx, item)
				if ctx.Err() != nil {
					return
				}
				post(func() {
					if ctx.Err() == nil && onDone != nil {
						onDone(idx, result)
					}
				})
			}(index, input)
		}
	}()
}

// Map executes work for every element of inputs concurrently within p's limit,
// preserving input order in the returned slice. If ctx is canceled, no further
// items are scheduled, already-running workers are waited on, and (nil, ctx.Err())
// is returned.
func Map[T any, R any](
	p *Pool,
	ctx context.Context,
	inputs []T,
	work func(context.Context, int, T) R,
) ([]R, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		return nil, nil
	}
	results := make([]R, len(inputs))
	var wg sync.WaitGroup
	for index, input := range inputs {
		if !p.acquire(ctx) {
			break
		}
		wg.Add(1)
		go func(idx int, item T) {
			defer wg.Done()
			defer p.release()
			if ctx.Err() != nil {
				return
			}
			results[idx] = work(ctx, idx, item)
		}(index, input)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// Runner coordinates a single latest-wins cancellable background task (for example,
// debounced translation, batch conversion, or single-image processing). Starting a
// new task cancels the previous one; stale completion callbacks are automatically
// dropped after Cancel, Close, or a superseding Run call.
type Runner struct {
	mu     sync.Mutex
	parent context.Context
	cancel context.CancelFunc
	closed bool
	seq    uint64
}

// NewRunner creates a Runner bound to parent (or context.Background() when nil).
func NewRunner(parent context.Context) *Runner {
	if parent == nil {
		parent = context.Background()
	}
	return &Runner{parent: parent}
}

// Cancel stops the currently running task (if any) and invalidates any in-flight
// callbacks without closing the runner for future Run calls.
func (r *Runner) Cancel() {
	r.mu.Lock()
	cancel := r.cancel
	r.cancel = nil
	r.seq++
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Close permanently stops the runner, canceling any active task and dropping all
// pending or future callbacks.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	cancel := r.cancel
	r.cancel = nil
	r.seq++
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Closed reports whether Close has been called or the parent context is done.
func (r *Runner) Closed() bool {
	r.mu.Lock()
	closed := r.closed
	parent := r.parent
	r.mu.Unlock()
	return closed || parent.Err() != nil
}

func (r *Runner) isCurrent(gen uint64) bool {
	r.mu.Lock()
	ok := !r.closed && r.seq == gen
	parent := r.parent
	r.mu.Unlock()
	return ok && parent.Err() == nil
}

// Run cancels any previous task on r and executes work in a background goroutine.
// If the task is still the latest active generation when work returns, post is
// invoked to deliver the result to onDone, re-verifying freshness inside post.
func Run[R any](
	r *Runner,
	work func(context.Context) R,
	post func(func()),
	onDone func(R),
) {
	if r == nil {
		return
	}
	if post == nil {
		post = func(fn func()) { fn() }
	}
	r.mu.Lock()
	if r.closed || r.parent.Err() != nil {
		r.mu.Unlock()
		return
	}
	prev := r.cancel
	r.seq++
	gen := r.seq
	ctx, cancel := context.WithCancel(r.parent)
	r.cancel = cancel
	r.mu.Unlock()

	if prev != nil {
		prev()
	}

	go func() {
		res := work(ctx)
		canceled := ctx.Err() != nil
		cancel()
		if canceled || !r.isCurrent(gen) {
			return
		}
		post(func() {
			if !r.isCurrent(gen) {
				return
			}
			if onDone != nil {
				onDone(res)
			}
		})
	}()
}

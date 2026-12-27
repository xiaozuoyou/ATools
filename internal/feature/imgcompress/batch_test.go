package imgcompressfeature

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func TestConcurrency(t *testing.T) {
	for cores, want := range map[int]int{0: 1, 1: 1, 2: 1, 4: 2, 6: 4, 8: 5, 16: 5, 64: 5} {
		if got := concurrency(cores); got != want {
			t.Errorf("%d cores: got %d, want %d", cores, got, want)
		}
	}
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("worker timed out")
		var zero T
		return zero
	}
}

func TestSharedLimitAndQueuedCancellation(t *testing.T) {
	started := make(chan struct{}, 12)
	release := make(chan struct{})
	var active, peak atomic.Int32
	pool := newCompressor(99, func(ctx context.Context, id string, input feature.ImageAttachment) BatchItem {
		count := active.Add(1)
		defer active.Add(-1)
		for prev := peak.Load(); prev < count; prev = peak.Load() {
			if peak.CompareAndSwap(prev, count) {
				break
			}
		}
		started <- struct{}{}
		<-release
		return BatchItem{ID: id}
	})
	posted := make(chan func(), 12)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	for range 2 {
		pool.submit(ctx, make([]BatchItem, 6), make([]feature.ImageAttachment, 6), func(fn func()) { posted <- fn }, func(int, BatchItem) { t.Fatal("stale callback applied") })
	}
	for range 5 {
		receive(t, started)
	}
	close(release)
	var callbacks []func()
	for range 12 {
		callbacks = append(callbacks, receive(t, posted))
	}
	if peak.Load() != 5 {
		t.Fatalf("peak = %d", peak.Load())
	}
	cancel()
	for _, fn := range callbacks {
		fn()
	}
}

func TestLoadingAndOutOfOrderResults(t *testing.T) {
	gates := map[string]chan struct{}{"a.png": make(chan struct{}), "b.png": make(chan struct{}), "c.png": make(chan struct{})}
	started := make(chan string, 3)
	plugin := New(nil, nil)
	plugin.pool = newCompressor(2, func(ctx context.Context, id string, input feature.ImageAttachment) BatchItem {
		started <- input.Name
		select {
		case <-ctx.Done():
			return BatchItem{}
		case <-gates[input.Name]:
		}
		item := loadingItem(id, input)
		item.Status = StatusCompressed
		item.OrigBytes, item.OutBytes = 100, 60
		item.OutputData = []byte{1}
		if input.Name == "c.png" {
			item.Status = StatusFailed
			item.ErrMsg = "坏图"
		}
		return item
	})
	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{{Name: "a.png"}, {Name: "b.png"}, {Name: "c.png"}}}
	tt := ui.NewTester(func() { plugin.RenderView(feature.ViewHost{InitialInput: &input}) }, 680, 380)
	defer tt.Close()
	first, second := receive(t, started), receive(t, started)
	if first == "c.png" || second == "c.png" || !tt.HasText("压缩中 0/3") || tt.HasText("复制图片") || tt.HasText("覆盖原文件") {
		t.Fatal(tt.Texts())
	}
	texts := tt.Texts()
	loading := 0
	for _, label := range texts {
		if label == "压缩中…" {
			loading++
		}
	}
	if loading != 3 {
		t.Fatal(tt.Texts())
	}
	close(gates["b.png"])
	waitForText(t, tt, "压缩中 1/3")
	texts = tt.Texts()
	firstRow := slices.Index(texts, "a.png")
	secondRow := slices.Index(texts, "b.png")
	thirdRow := slices.Index(texts, "c.png")
	sizes := slices.Index(texts, "100 B → 60 B")
	if !tt.HasText("复制图片") || !(0 <= firstRow && firstRow < secondRow && secondRow < sizes && sizes < thirdRow) {
		t.Fatal(texts)
	}
	close(gates["c.png"])
	waitForText(t, tt, "压缩失败")
	close(gates["a.png"])
	waitForText(t, tt, "完成 2 张 · 失败 1 张")
	if !tt.HasText("共减少 80 B") || tt.HasText("压缩中…") || len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Texts())
	}
}

func TestClearAndCloseCancelCompression(t *testing.T) {
	started := make(chan context.Context, 2)
	plugin := NewWithOptions(Options{PickFiles: func(done func([]string, error)) { done([]string{"new.png"}, nil) }})
	plugin.pool = newCompressor(1, func(ctx context.Context, id string, input feature.ImageAttachment) BatchItem {
		started <- ctx
		<-ctx.Done()
		return loadingItem(id, input)
	})
	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{{Name: "old.png"}, {Name: "queued.png"}}}
	tt := ui.NewTester(func() { plugin.RenderView(feature.ViewHost{InitialInput: &input}) }, 680, 380)
	old := receive(t, started)
	if err := tt.Click("清空列表"); err != nil {
		t.Fatal(err)
	}
	receive(t, old.Done())
	if err := tt.Click("选择图片文件"); err != nil {
		t.Fatal(err)
	}
	current := receive(t, started)
	tt.Frame()
	if current.Err() != nil || tt.HasText("old.png") || !tt.HasText("new.png") || len(tt.Untracked())+len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Texts())
	}
	tt.Close()
	receive(t, current.Done())
}

func TestDetachedBatchIsolatedFromPanelCancelBatch(t *testing.T) {
	started := make(chan context.Context, 2)
	plugin := New(nil, nil)
	plugin.pool = newCompressor(2, func(ctx context.Context, id string, input feature.ImageAttachment) BatchItem {
		started <- ctx
		<-ctx.Done()
		return loadingItem(id, input)
	})

	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{{Name: "a.png"}}}
	detachedTT := ui.NewTester(func() {
		plugin.RenderView(feature.ViewHost{InitialInput: &input, Detached: true})
	}, 680, 380)
	detachedCtx := receive(t, started)

	panelTT := ui.NewTester(func() {
		plugin.RenderView(feature.ViewHost{InitialInput: &input})
	}, 680, 380)
	panelCtx := receive(t, started)

	// Main panel hide calls CancelBatch: must cancel panel batch ONLY, not detached window.
	plugin.CancelBatch()
	receive(t, panelCtx.Done())
	if detachedCtx.Err() != nil {
		t.Fatal("CancelBatch unexpectedly canceled detached compression batch")
	}

	panelTT.Close()
	if detachedCtx.Err() != nil {
		t.Fatal("closing panel view unexpectedly canceled detached compression batch")
	}

	// Closing detached window cancels its own batch via ui.OnCleanup.
	detachedTT.Close()
	receive(t, detachedCtx.Done())
}

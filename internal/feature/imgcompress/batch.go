package imgcompressfeature

import (
	"context"
	"path/filepath"
	"strings"

	"atools/internal/async"
	"atools/internal/feature"
)

type compressFunc func(context.Context, string, feature.ImageAttachment) BatchItem

type compressor struct {
	pool *async.Pool
	run  compressFunc
}

func concurrency(cpus int) int {
	return async.Concurrency(cpus)
}

func defaultCompressor() compressor {
	return compressor{pool: async.DefaultPool(), run: compressAttachment}
}

func newCompressor(limit int, run compressFunc) compressor {
	return compressor{pool: async.NewPool(limit), run: run}
}

func loadingItem(id string, att feature.ImageAttachment) BatchItem {
	name := strings.TrimSpace(att.Name)
	if name == "" {
		name = "剪贴板图片.png"
		if att.SourcePath != "" {
			name = filepath.Base(att.SourcePath)
		}
	}
	return BatchItem{ID: id, Name: name, SourcePath: att.SourcePath, OrigBytes: len(att.Data), Status: StatusLoading}
}

func (c compressor) submit(ctx context.Context, rows []BatchItem, inputs []feature.ImageAttachment, post func(func()), apply func(int, BatchItem)) {
	async.RunBatch(c.pool, ctx, inputs, func(ctx context.Context, index int, input feature.ImageAttachment) BatchItem {
		return c.run(ctx, rows[index].ID, input)
	}, post, apply)
}

func (f *Feature) setCancel(cancel context.CancelFunc) {
	f.cancelMu.Lock()
	f.cancel = cancel
	f.cancelMu.Unlock()
}

func (f *Feature) CancelBatch() {
	f.cancelMu.Lock()
	cancel := f.cancel
	f.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

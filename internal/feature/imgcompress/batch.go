package imgcompressfeature

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"

	"atools/internal/feature"
)

type compressFunc func(context.Context, string, feature.ImageAttachment) BatchItem

type compressor struct {
	slots chan struct{}
	run   compressFunc
}

func concurrency(cpus int) int {
	return max(1, min(5, cpus*2/3))
}

func defaultCompressor() compressor {
	return newCompressor(concurrency(min(runtime.NumCPU(), runtime.GOMAXPROCS(0))), compressAttachment)
}

func newCompressor(limit int, run compressFunc) compressor {
	return compressor{slots: make(chan struct{}, max(1, min(5, limit))), run: run}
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

func (pool compressor) submit(ctx context.Context, rows []BatchItem, inputs []feature.ImageAttachment, post func(func()), apply func(int, BatchItem)) {
	go func() {
		for index, input := range inputs {
			select {
			case <-ctx.Done():
				return
			case pool.slots <- struct{}{}:
			}
			go func() {
				defer func() { <-pool.slots }()
				if ctx.Err() != nil {
					return
				}
				result := pool.run(ctx, rows[index].ID, input)
				if ctx.Err() != nil {
					return
				}
				post(func() {
					if ctx.Err() == nil {
						apply(index, result)
					}
				})
			}()
		}
	}()
}

func (f *Feature) CancelBatch() {
	if f.cancel != nil {
		f.cancel()
	}
}

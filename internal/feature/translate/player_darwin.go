//go:build darwin

package translatefeature

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func playMP3Audio(ctx context.Context, data []byte) error {
	return playMP3AudioWith(ctx, data, func(runCtx context.Context, path string) error {
		return exec.CommandContext(runCtx, "afplay", path).Run()
	})
}

func playMP3AudioWith(ctx context.Context, data []byte, runAfplay func(context.Context, string) error) error {
	if len(data) == 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	tmp, err := os.CreateTemp("", "atools-tts-*.mp3")
	if err != nil {
		return fmt.Errorf("创建语音临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入语音临时文件失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭语音临时文件失败: %w", err)
	}

	if err := runAfplay(ctx, tmpPath); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if errors.Is(err, context.Canceled) {
			return context.Canceled
		}
		return fmt.Errorf("语音播放失败: %w", err)
	}
	return nil
}

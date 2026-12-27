//go:build !darwin

package translatefeature

import (
	"context"
	"errors"
)

func playMP3Audio(ctx context.Context, _ []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("当前平台暂不支持语音朗读")
}

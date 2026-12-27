//go:build darwin

package translatefeature

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlayMP3AudioDarwinTempFileAndCancel(t *testing.T) {
	// Empty data is a no-op.
	called := false
	if err := playMP3AudioWith(context.Background(), nil, func(context.Context, string) error {
		called = true
		return nil
	}); err != nil || called {
		t.Fatalf("empty data = (%v, called=%v), want (nil, false)", err, called)
	}

	// Pre-canceled context exits before creating file or calling runner.
	canceledCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if err := playMP3AudioWith(canceledCtx, []byte("ID3"), func(context.Context, string) error {
		t.Fatal("runner must not be called for canceled context")
		return nil
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled err = %v, want context.Canceled", err)
	}

	// Successful run writes exact MP3 bytes to a .mp3 temp file and removes it afterwards.
	var seenPath string
	var seenBytes []byte
	err := playMP3AudioWith(context.Background(), []byte("ID3-test-audio"), func(_ context.Context, path string) error {
		seenPath = path
		if filepath.Ext(path) != ".mp3" {
			t.Errorf("temp file ext = %q, want .mp3", filepath.Ext(path))
		}
		var readErr error
		seenBytes, readErr = os.ReadFile(path)
		return readErr
	})
	if err != nil {
		t.Fatalf("playMP3AudioWith failed: %v", err)
	}
	if string(seenBytes) != "ID3-test-audio" {
		t.Fatalf("temp file bytes = %q, want ID3-test-audio", seenBytes)
	}
	if _, statErr := os.Stat(seenPath); !os.IsNotExist(statErr) {
		t.Fatalf("temp file %q was not cleaned up: %v", seenPath, statErr)
	}

	// Real subprocess cancellation via exec.CommandContext removes temp file and cancels promptly.
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- playMP3AudioWith(ctx, []byte("ID3-sleep"), func(runCtx context.Context, path string) error {
			started <- path
			return exec.CommandContext(runCtx, "/bin/sleep", "10").Run()
		})
	}()

	tmpPath := <-started
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled playback err = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subprocess was not killed promptly on context cancellation")
	}
	if _, statErr := os.Stat(tmpPath); !os.IsNotExist(statErr) {
		t.Fatalf("temp file %q leaked after cancel: %v", tmpPath, statErr)
	}

	// Command failure surfaces error and removes temp file.
	var failedPath string
	err = playMP3AudioWith(context.Background(), []byte("ID3-err"), func(_ context.Context, path string) error {
		failedPath = path
		return errors.New("exit status 1")
	})
	if err == nil || !strings.Contains(err.Error(), "语音播放失败") {
		t.Fatalf("expected wrapped playback error, got %v", err)
	}
	if _, statErr := os.Stat(failedPath); !os.IsNotExist(statErr) {
		t.Fatalf("temp file %q leaked on error: %v", failedPath, statErr)
	}
}

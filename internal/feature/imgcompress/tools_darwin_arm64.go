//go:build darwin && arm64

package imgcompressfeature

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

//go:embed tools/darwin-arm64/*
var bundledToolsFS embed.FS

var (
	toolsOnce sync.Once
	toolsInfo toolPaths
	toolsErr  error
)

func resolveTools() (toolPaths, error) {
	toolsOnce.Do(func() {
		toolsInfo, toolsErr = extractBundledTools()
	})
	return toolsInfo, toolsErr
}

func extractBundledTools() (toolPaths, error) {
	entries, err := fs.ReadDir(bundledToolsFS, "tools/darwin-arm64")
	if err != nil {
		return toolPaths{}, err
	}

	h := sha256.New()
	files := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		data, err := bundledToolsFS.ReadFile("tools/darwin-arm64/" + name)
		if err != nil {
			return toolPaths{}, err
		}
		files[name] = data
		_, _ = h.Write([]byte(name))
		_, _ = h.Write(data)
	}
	digest := hex.EncodeToString(h.Sum(nil))[:12]

	baseDir, err := os.UserCacheDir()
	if err != nil || baseDir == "" {
		baseDir = os.TempDir()
	}
	targetDir := filepath.Join(baseDir, "ATools", "imgtools-"+digest)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		// Fall back to os.TempDir() if UserCacheDir is restricted (e.g. sandboxed test environments).
		targetDir = filepath.Join(os.TempDir(), "atools-imgtools-"+digest)
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return toolPaths{}, err
		}
	}

	for name, data := range files {
		dst := filepath.Join(targetDir, name)
		if info, err := os.Stat(dst); err == nil && info.Size() == int64(len(data)) {
			continue
		}
		tmp, err := os.CreateTemp(targetDir, ".extract-*.tmp")
		if err != nil {
			return toolPaths{}, err
		}
		tmpName := tmp.Name()
		if _, err := tmp.Write(data); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return toolPaths{}, err
		}
		if err := tmp.Chmod(0o755); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
			return toolPaths{}, err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmpName)
			return toolPaths{}, err
		}
		if err := os.Rename(tmpName, dst); err != nil {
			_ = os.Remove(tmpName)
			return toolPaths{}, err
		}
	}

	return toolPaths{
		pngquant: filepath.Join(targetDir, "pngquant"),
		cjpeg:    filepath.Join(targetDir, "cjpeg"),
	}, nil
}

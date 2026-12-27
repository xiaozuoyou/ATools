//go:build darwin && arm64

package imgcompressfeature

import (
	"embed"
	"os"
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
		baseDir, _ := os.UserCacheDir()
		toolsInfo, toolsErr = extractToolsFromFS(bundledToolsFS, "tools/darwin-arm64", baseDir, os.TempDir())
	})
	return toolsInfo, toolsErr
}

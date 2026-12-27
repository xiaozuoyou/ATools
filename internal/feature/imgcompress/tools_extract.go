package imgcompressfeature

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

func extractToolsFromFS(fsys fs.FS, subdir, primaryBase, fallbackBase string) (toolPaths, error) {
	entries, err := fs.ReadDir(fsys, subdir)
	if err != nil {
		return toolPaths{}, err
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	h := sha256.New()
	files := make(map[string][]byte, len(names))
	for _, name := range names {
		data, err := fs.ReadFile(fsys, subdir+"/"+name)
		if err != nil {
			return toolPaths{}, err
		}
		files[name] = data
		_, _ = h.Write([]byte(name))
		_, _ = h.Write(data)
	}
	digest := hex.EncodeToString(h.Sum(nil))[:12]

	if primaryBase == "" {
		primaryBase = fallbackBase
	}
	targetDir := filepath.Join(primaryBase, "ATools", "imgtools-"+digest)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		// Fall back when UserCacheDir is restricted (e.g. sandboxed test environments).
		targetDir = filepath.Join(fallbackBase, "atools-imgtools-"+digest)
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return toolPaths{}, err
		}
	}

	for _, name := range names {
		data := files[name]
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

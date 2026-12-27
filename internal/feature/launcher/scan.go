package launcherfeature

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var localizedName = func(string) string { return "" }

func applicationRoots() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	roots := []string{"/Applications", "/System/Applications", "/System/Library/CoreServices/Applications", "/System/Cryptexes/App/System/Applications"}
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		roots = append(roots, filepath.Join(home, "Applications"))
	}
	return roots
}

func validBundle(root, path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".app") {
		return false
	}
	for dir := path; ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return false
		}
		if dir == root {
			break
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
	contents := filepath.Join(path, "Contents")
	info, err := os.Lstat(contents)
	if err != nil || !info.IsDir() {
		return false
	}
	info, err = os.Lstat(filepath.Join(contents, "Info.plist"))
	return err == nil && info.Mode().IsRegular()
}

func (tool *Feature) scan() []application {
	var apps []application
	for _, root := range tool.roots {
		info, err := os.Lstat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		var visit func(string, int)
		visit = func(dir string, remaining int) {
			entries, _ := os.ReadDir(dir)
			for _, entry := range entries {
				if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				if !strings.EqualFold(filepath.Ext(path), ".app") {
					if remaining > 0 {
						visit(path, remaining-1)
					}
					continue
				}
				if !validBundle(root, path) {
					continue
				}
				base := strings.TrimSuffix(entry.Name(), filepath.Ext(path))
				name := strings.TrimSuffix(tool.displayName(path), ".app")
				if name == "" {
					name = base
				}
				apps = append(apps, application{root: root, path: path, name: name, keys: searchKeys(name, base)})
			}
		}
		visit(root, 2)
	}
	return apps
}

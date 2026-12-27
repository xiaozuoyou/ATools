//go:build !(darwin && arm64)

package imgcompressfeature

import "os/exec"

func resolveTools() (toolPaths, error) {
	var tp toolPaths
	if p, err := exec.LookPath("pngquant"); err == nil {
		tp.pngquant = p
	}
	if p, err := exec.LookPath("cjpeg"); err == nil {
		tp.cjpeg = p
	}
	return tp, nil
}

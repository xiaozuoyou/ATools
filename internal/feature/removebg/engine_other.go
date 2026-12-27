//go:build !darwin

package removebg

import "errors"

func cutout([]byte) ([]byte, []byte, error) {
	return nil, nil, errors.New("去除背景需要 macOS 14 或更高版本")
}

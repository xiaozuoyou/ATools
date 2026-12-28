//go:build !darwin

package ocr

func recognizeBytes([]byte) (string, error) {
	return "", ErrUnsupportedPlatform
}

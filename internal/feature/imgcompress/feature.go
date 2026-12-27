package imgcompressfeature

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "imgcompress"
	accentColor = "#EC4899"
)

var imageCompressIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/></svg>`,
)

// BatchItem represents one image in the automatic lossless compression batch.
type BatchItem struct {
	ID         string
	Name       string
	SourcePath string // empty for clipboard-only images
	Format     string
	Ext        string
	Width      int
	Height     int
	OrigBytes  int
	OutBytes   int
	Status     ItemStatus
	Overwritten bool
	ErrMsg     string
	OutputData []byte
	Thumb      *ui.Bitmap
}

// SavedBytes returns bytes saved for this item (>= 0).
func (it BatchItem) SavedBytes() int {
	if it.Status != StatusCompressed || it.OutBytes >= it.OrigBytes {
		return 0
	}
	return it.OrigBytes - it.OutBytes
}

// Equal compares BatchItems by display state for reactive UI diffing.
func (it BatchItem) Equal(other BatchItem) bool {
	return it.ID == other.ID &&
		it.Name == other.Name &&
		it.SourcePath == other.SourcePath &&
		it.Width == other.Width &&
		it.Height == other.Height &&
		it.OrigBytes == other.OrigBytes &&
		it.OutBytes == other.OutBytes &&
		it.Status == other.Status &&
		it.Overwritten == other.Overwritten &&
		it.ErrMsg == other.ErrMsg
}

// Options configures platform dialogs and clipboard integration for the image compressor.
type Options struct {
	CopyImage     func(pngData []byte) error
	PickFiles     func(done func(paths []string, err error))
	SaveFile      func(defaultName string, data []byte, done func(savedPath string, err error))
	PickDirectory func(done func(dirPath string, err error))
}

// Feature provides automatic zero-config lossless PNG/JPEG compression and contextual image recognition.
type Feature struct {
	copyImage     func(pngData []byte) error
	pickFiles     func(done func(paths []string, err error))
	saveFile      func(defaultName string, data []byte, done func(savedPath string, err error))
	pickDirectory func(done func(dirPath string, err error))
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in image compressor plugin with copy and save callbacks.
func New(
	copyImage func(pngData []byte) error,
	saveFile func(defaultName string, data []byte, done func(savedPath string, err error)),
) *Feature {
	return NewWithOptions(Options{
		CopyImage: copyImage,
		SaveFile:  saveFile,
	})
}

// NewWithOptions creates the built-in image compressor plugin with full file/directory dialog callbacks.
func NewWithOptions(opts Options) *Feature {
	return &Feature{
		copyImage:     opts.CopyImage,
		pickFiles:     opts.PickFiles,
		saveFile:      opts.SaveFile,
		pickDirectory: opts.PickDirectory,
	}
}

// Meta describes the image compression plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "图片压缩",
		Description: "视觉无损压缩 PNG / JPEG（内置 pngquant + mozjpeg，支持多图批量）",
		Version:     version.Current,
		Keywords:    []string{"图片压缩", "视觉无损", "压缩", "压图", "图片", "tinypng", "pngquant", "mozjpeg", "image", "img", "compress", "png", "jpg", "jpeg", "tpys"},
		Placeholder: "拖入或粘贴图片自动视觉无损压缩",
		IconSVG:     imageCompressIconSVG,
		Color:       accentColor,
	}
}

// Match returns nil; Registry matches by keywords and MatchInput handles pasted/dropped images.
func (f *Feature) Match(string) []feature.Result {
	return nil
}

// MatchScoped returns nil because this feature renders a dedicated CustomViewFeature panel.
func (f *Feature) MatchScoped(string) []feature.Result {
	return nil
}

// MatchInput recognizes pasted/dropped single or multiple images on the home launcher.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	atts := input.Attachments()
	if len(atts) == 0 {
		return nil
	}
	var sub string
	if len(atts) == 1 {
		a := atts[0]
		sub = FormatByteSize(len(a.Data))
		if a.Width > 0 && a.Height > 0 {
			sub = fmt.Sprintf("%d×%d · %s", a.Width, a.Height, sub)
		}
		if a.Name != "" {
			sub = a.Name + " · " + sub
		}
	} else {
		total := 0
		for _, a := range atts {
			total += len(a.Data)
		}
		sub = fmt.Sprintf("共 %d 张图片 · %s", len(atts), FormatByteSize(total))
	}

	payloadCopy := input
	payloadCopy.Action = "compress"
	return []feature.Result{{
		ID:        FeatureID + ":ctx:compress",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "图片压缩",
		Subtitle:  sub,
		Meta:      "视觉无损压缩",
		IconSVG:   imageCompressIconSVG,
		IconColor: accentColor,
		Score:     160,
		Payload:   &payloadCopy,
	}}
}

// CompressAttachment runs automatic lossless compression on one image attachment.
func CompressAttachment(id string, att feature.ImageAttachment) BatchItem {
	name := strings.TrimSpace(att.Name)
	if name == "" {
		if att.SourcePath != "" {
			name = filepath.Base(att.SourcePath)
		} else {
			name = "剪贴板图片.png"
		}
	}
	res, err := OptimizeImage(att.Data)
	if err != nil {
		return BatchItem{
			ID:         id,
			Name:       name,
			SourcePath: att.SourcePath,
			OrigBytes:  len(att.Data),
			Status:     StatusFailed,
			ErrMsg:     err.Error(),
		}
	}
	bm, _ := ui.DecodeBitmapScaled(res.Data, 144)
	return BatchItem{
		ID:         id,
		Name:       name,
		SourcePath: att.SourcePath,
		Format:     res.Format,
		Ext:        res.Ext,
		Width:      res.Width,
		Height:     res.Height,
		OrigBytes:  res.OrigBytes,
		OutBytes:   res.OutBytes,
		Status:     res.Status,
		OutputData: res.Data,
		Thumb:      bm,
	}
}

// CompressFilePath reads path from disk and runs automatic lossless compression.
func CompressFilePath(id, path string) BatchItem {
	name := filepath.Base(path)
	raw, err := os.ReadFile(path)
	if err != nil {
		return BatchItem{
			ID:         id,
			Name:       name,
			SourcePath: path,
			Status:     StatusFailed,
			ErrMsg:     "读取文件失败",
		}
	}
	return CompressAttachment(id, feature.ImageAttachment{
		Data:       raw,
		Name:       name,
		SourcePath: path,
	})
}

// ToClipboardPNG converts encoded image bytes into PNG bytes suitable for mygo.Clipboard.WriteImage.
func ToClipboardPNG(data []byte, format string) ([]byte, error) {
	if strings.EqualFold(format, "png") {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// IsSupportedImagePath reports whether path has a supported image file extension.
func IsSupportedImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

// SuggestOutputName generates a clean default filename for saving a single compressed copy.
func SuggestOutputName(origName, fallbackExt string) string {
	ext := filepath.Ext(origName)
	if ext == "" {
		ext = fallbackExt
	}
	if ext == "" {
		ext = ".png"
	}
	base := strings.TrimSpace(origName)
	if base == "" {
		base = "image"
	} else {
		base = filepath.Base(base)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		if base == "" {
			base = "image"
		}
	}
	return base + "-compressed" + ext
}

// FormatByteSize formats a byte count into a compact human-readable string.
func FormatByteSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024.0*1024.0))
	}
}

// FormatSavedPercent formats the percentage saved from orig to out (e.g. "-28.4%").
func FormatSavedPercent(orig, out int) string {
	if orig <= 0 || out >= orig {
		return "0%"
	}
	pct := float64(orig-out) * 100.0 / float64(orig)
	return fmt.Sprintf("-%.1f%%", pct)
}

package imgcompressfeature

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	icPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.Space2XL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
		s.Overflow(s.Scroll),
	)
	icEmptyCardStyle = s.Of(
		theme.CardStyle,
		s.Grow(1),
		s.Padding(theme.Space5XL+theme.SpaceXS),
		s.Gap(theme.SpaceXL),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	icEmptyTitleStyle = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
	icEmptySubStyle   = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextMuted))

	icPreviewCardStyle = s.Of(
		theme.CardStyle,
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.Space2XL),
	)
	icThumbFrameStyle = s.Of(
		s.Width(84),
		s.Height(60),
		s.NoShrink(true),
		s.Radius(theme.RadiusMD),
		s.Overflow(s.Clip),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	icThumbFillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	icStatsColStyle  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(theme.SpaceXS))
	icNameStyle      = s.Of(s.FontSize(theme.FontSizeControl), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
	icDimStyle       = s.Of(s.FontSize(theme.FontSizeMicro), s.FontFeatures("tnum"), s.TextColor(theme.TextMuted), s.SingleLine(true))
	icSizeRowStyle   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD))
	icSizeTextStyle  = s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.TextPrimary))
	icDeltaGoodStyle = s.Of(s.FontSize(theme.FontSizeSub), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.SuccessText))
	icDeltaWarnStyle = s.Of(s.FontSize(theme.FontSizeSub), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.WarningText))

	icRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceLG),
		s.Width(s.Fill),
	)
	icLabelStyle  = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextMuted), s.NoShrink(true))
	icSliderStyle = s.Of(s.Grow(1))
	icValStyle    = s.Of(s.FontSize(theme.FontSizeSub), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.TextPrimary), s.Width(42), s.TextAlign(s.End), s.NoShrink(true))

	icActionRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(theme.SpaceLG),
		s.Width(s.Fill),
	)
	icSecondaryBtnStyle = s.Of(theme.ButtonSecondaryActionStyle, s.MinWidth(104))
	icPrimaryBtnStyle   = s.Of(theme.ButtonPrimaryActionStyle, s.MinWidth(104))
	icStatusStyle       = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.TextAlign(s.Center), s.Width(s.Fill))
)

var maxWidthChoices = []int{0, 1920, 1280, 800}

type sourceImage struct {
	data   []byte
	name   string
	bitmap *ui.Bitmap
}

// RenderView renders the interactive pure-Go image compression panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()

	var initSrc *sourceImage
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputImage && len(host.InitialInput.ImageData) > 0 {
		bm, _ := ui.DecodeBitmapScaled(host.InitialInput.ImageData, 200)
		name := host.InitialInput.ImageName
		if name == "" {
			name = "剪贴板图片.png"
		}
		initSrc = &sourceImage{
			data:   host.InitialInput.ImageData,
			name:   name,
			bitmap: bm,
		}
	}

	srcSig := ui.NewSignalFunc(initSrc, func(a, b *sourceImage) bool { return a == b })
	fmtIdx := ui.NewSignal(0) // 0=JPEG, 1=PNG
	maxWIdx := ui.NewSignal(0)
	quality := ui.NewSignal(75.0)
	bestPNG := ui.NewSignal(true)
	statusMsg := ui.NewSignal("")
	actionTag := ui.NewSignal("") // "", "copied", "saved"

	var cancelTimer func()
	cleaned := false
	ui.OnCleanup(func() {
		cleaned = true
		if cancelTimer != nil {
			cancelTimer()
		}
	})

	flashAction := func(tag, msg string) {
		actionTag.Set(tag)
		statusMsg.Set(msg)
		if cancelTimer != nil {
			cancelTimer()
		}
		cancelTimer = c.After(1800*time.Millisecond, func() {
			if !cleaned {
				actionTag.Set("")
			}
		})
	}

	loadBytes := func(raw []byte, name string) {
		if len(raw) == 0 {
			statusMsg.Set("剪贴板中未检测到图片")
			return
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			statusMsg.Set("不支持的图片格式")
			return
		}
		bm, _ := ui.DecodeBitmapScaled(raw, 200)
		if name == "" {
			name = "剪贴板图片.png"
		}
		srcSig.Set(&sourceImage{data: raw, name: name, bitmap: bm})
		statusMsg.Set("")
	}

	pasteFromClipboard := func() {
		data := c.Clipboard().Data(transfer.FileList, transfer.PNG)
		if files, err := data.Files(); err == nil && len(files) > 0 {
			for _, p := range files {
				if IsSupportedImagePath(p) {
					if raw, name, _, _, err := LoadImageFile(p); err == nil {
						loadBytes(raw, name)
						return
					}
				}
			}
		}
		if pngBytes, err := data.Read(transfer.PNG); err == nil && len(pngBytes) > 0 {
			loadBytes(pngBytes, "剪贴板图片.png")
			return
		}
		statusMsg.Set("剪贴板中未检测到图片")
	}

	compressed := ui.NewMemoFunc(func() CompressResult {
		src := srcSig.Get()
		if src == nil || len(src.data) == 0 {
			return CompressResult{}
		}
		format := FormatJPEG
		if fmtIdx.Get() == 1 {
			format = FormatPNG
		}
		idx := max(0, min(maxWIdx.Get(), len(maxWidthChoices)-1))
		opts := CompressOptions{
			Format:   format,
			Quality:  int(math.Round(quality.Get())),
			MaxWidth: maxWidthChoices[idx],
			BestPNG:  bestPNG.Get(),
		}
		res, err := Compress(src.data, opts)
		if err != nil {
			return CompressResult{OrigBytes: len(src.data)}
		}
		return res
	}, func(a, b CompressResult) bool {
		return a.OrigBytes == b.OrigBytes &&
			a.OutBytes == b.OutBytes &&
			a.OutW == b.OutW &&
			a.OutH == b.OutH &&
			a.Format == b.Format &&
			bytes.Equal(a.Data, b.Data)
	})

	copyOutput := func() {
		res := compressed.Peek()
		if len(res.Data) == 0 {
			return
		}
		pngBytes, err := ToClipboardPNG(res.Data, res.Format)
		if err != nil {
			statusMsg.Set("转换剪贴板图片失败")
			return
		}
		if f.copyImage != nil {
			if err := f.copyImage(pngBytes); err != nil {
				statusMsg.Set("写入剪贴板失败")
				return
			}
		}
		flashAction("copied", "已复制压缩图片到剪贴板")
	}

	saveOutput := func() {
		src := srcSig.Peek()
		res := compressed.Peek()
		if src == nil || len(res.Data) == 0 || f.saveFile == nil {
			return
		}
		name := SuggestOutputName(src.name, res.Format)
		outData := bytes.Clone(res.Data)
		f.saveFile(name, outData, func(savedPath string, err error) {
			if cleaned {
				return
			}
			if err != nil {
				statusMsg.Set("保存失败：" + err.Error())
				return
			}
			if savedPath == "" {
				return
			}
			flashAction("saved", "已保存："+savedPath)
		})
	}

	ui.Column().
		Style(icPanelStyle).
		OnFileDrop(func(files []string) {
			for _, p := range files {
				if IsSupportedImagePath(p) {
					if raw, name, _, _, err := LoadImageFile(p); err == nil {
						loadBytes(raw, name)
						return
					}
				}
			}
		}).
		Children(func() {
			ui.Show(func() bool { return srcSig.Get() == nil }, func() {
				ui.Column().Style(icEmptyCardStyle).Children(func() {
					ui.Text("等待图片输入").Style(icEmptyTitleStyle)
					ui.Text("点击下方按钮粘贴剪贴板图片，或直接拖入 PNG / JPEG 文件").Style(icEmptySubStyle)
					ui.Button("粘贴剪贴板图片").Label("粘贴剪贴板图片").Style(theme.ButtonPrimaryActionStyle).OnClick(pasteFromClipboard)
					ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
						ui.Text(statusMsg).Style(icStatusStyle)
					})
				})
			}, func() {
				// Preview & compression stats card
				ui.Row().Style(icPreviewCardStyle).Children(func() {
					ui.DynamicOn(srcSig.Get, func(src *sourceImage) {
						if src != nil && src.bitmap != nil {
							ui.Box().Style(icThumbFrameStyle).Children(func() {
								ui.Image(src.bitmap).Fit(ui.Cover).Style(icThumbFillStyle)
							})
						}
					})
					ui.Column().Style(icStatsColStyle).Children(func() {
						ui.Text(func() string {
							if src := srcSig.Get(); src != nil {
								return src.name
							}
							return ""
						}).Style(icNameStyle)
						ui.Text(func() string {
							res := compressed.Get()
							if res.OrigW == 0 {
								return ""
							}
							if res.OrigW == res.OutW && res.OrigH == res.OutH {
								return fmt.Sprintf("%d×%d · %s", res.OrigW, res.OrigH, string(res.Format))
							}
							return fmt.Sprintf("%d×%d → %d×%d · %s", res.OrigW, res.OrigH, res.OutW, res.OutH, string(res.Format))
						}).Label("压缩尺寸信息").Style(icDimStyle)
						ui.Row().Style(icSizeRowStyle).Children(func() {
							ui.Text(func() string {
								res := compressed.Get()
								return fmt.Sprintf("%s → %s", FormatByteSize(res.OrigBytes), FormatByteSize(res.OutBytes))
							}).Label("压缩体积对比").Style(icSizeTextStyle)
							ui.Text(func() string {
								res := compressed.Get()
								return FormatDelta(res.OrigBytes, res.OutBytes)
							}).Label("压缩率").Style(s.Dynamic(func() s.Attr {
								res := compressed.Get()
								if res.OutBytes <= res.OrigBytes {
									return icDeltaGoodStyle
								}
								return icDeltaWarnStyle
							}))
						})
					})
				})

				// Format / resize / quality controls card
				ui.Column().Style(theme.CardFormStyle).Children(func() {
					ui.Row().Style(icRowStyle).Children(func() {
						ui.Text("格式").Style(icLabelStyle)
						ui.Segmented(fmtIdx, "JPEG", "PNG").Label("输出格式")
						ui.Text("宽度").Style(icLabelStyle)
						ui.Segmented(maxWIdx, "原尺寸", "≤1920", "≤1280", "≤800").Label("最大宽度")
					})

					ui.Show(func() bool { return fmtIdx.Get() == 0 }, func() {
						ui.Row().Style(icRowStyle).Children(func() {
							ui.Text("质量").Style(icLabelStyle)
							ui.Slider(quality, 10, 100).Label("压缩质量").Style(icSliderStyle)
							ui.Text(func() string {
								return fmt.Sprintf("%d%%", int(math.Round(quality.Get())))
							}).Style(icValStyle)
						})
					}, func() {
						ui.Row().Style(icRowStyle).Children(func() {
							ui.Checkbox(bestPNG, "最高压缩等级（无损）")
						})
					})
				})

				// Actions
				ui.Row().Style(icActionRowStyle).Children(func() {
					ui.Button("粘贴新图").Label("粘贴新图").Style(icSecondaryBtnStyle).OnClick(pasteFromClipboard)
					ui.Button(func() string {
						if actionTag.Get() == "copied" {
							return "已复制"
						}
						return "复制图片"
					}).Label("复制图片").Style(icSecondaryBtnStyle).OnClick(copyOutput)
					ui.Button(func() string {
						if actionTag.Get() == "saved" {
							return "已保存"
						}
						return "保存文件"
					}).Label("保存文件").Style(icPrimaryBtnStyle).OnClick(saveOutput)
				})

				ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
					ui.Text(statusMsg).Style(icStatusStyle)
				})
			})
		})
}

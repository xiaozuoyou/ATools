package qrcodefeature

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

const (
	modeGenerate = 0
	modeDecode   = 1
)

type generatedQR struct {
	png    []byte
	bitmap *ui.Bitmap
	size   int
	level  RecoveryLevel
}

type decodedPhoto struct {
	bitmap *ui.Bitmap
	name   string
}

var (
	qrPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
	)
	qrTopBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	qrColumnsStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Gap(theme.SpaceLG),
	)
	qrCardStyle = s.Of(
		theme.CardStyle,
		s.Width(0),
		s.Grow(1),
		s.Height(s.Fill),
	)
	qrCardHeaderStyle = s.Of(
		s.Height(theme.BtnHeightCompact),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	qrCardTitleStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.TextMuted),
	)
	qrMetaHintStyle = s.Of(
		s.FontSize(theme.FontSizeMicro),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextMuted),
		s.SingleLine(true),
	)
	qrTextAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.FontSize(theme.FontSizeBody),
		s.Background(theme.BgResultField),
		s.TextColor(theme.TextPrimary),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
		s.Radius(theme.RadiusSM),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
	)
	qrResultBoxStyle = s.Of(
		qrTextAreaStyle,
		s.Overflow(s.Scroll),
	)
	qrResultTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeBody),
		s.TextColor(theme.TextPrimary),
	)
	qrPlaceholderStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextMuted),
		s.TextAlign(s.Center),
	)
	qrPreviewFrameStyle = s.Of(
		s.Width(s.Fill),
		s.Height(0),
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	qrOptionRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceSM),
		s.Width(s.Fill),
	)
	qrOptionLabelStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextSecondary),
		s.NoShrink(true),
	)
	qrActionRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	qrBtnGroupStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	qrErrorBoxStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceLG),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderDangerHover),
	)
	qrErrorTextStyle = s.Of(
		s.Width(s.Fill),
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.DangerText),
	)
	qrStatusStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.TextColor(theme.TextSecondary),
		s.SingleLine(true),
	)
)

// RenderView renders the interactive QR code generator and decoder view.
func (f *Feature) RenderView(host feature.ViewHost) {
	ctx := ui.Current()

	initialMode := modeGenerate
	initialText := ""
	var initialPhoto *feature.ImageAttachment
	if host.InitialInput != nil {
		switch host.InitialInput.Kind {
		case feature.InputImage:
			if photos := host.InitialInput.Attachments(); len(photos) == 1 {
				initialMode = modeDecode
				p := photos[0]
				initialPhoto = &p
			}
		case feature.InputText:
			if host.InitialInput.Action != actionDecode {
				initialText = strings.TrimSpace(host.InitialInput.Text)
			}
		}
	}

	modeIdx := ui.NewSignal(initialMode)
	statusText := ui.NewSignal("")

	// Generate mode state
	inputText := ui.NewSignal(initialText)
	levelIdx := ui.NewSignal(int(DefaultLevel))
	sizeIdx := ui.NewSignal(DefaultSizeIndex)
	qrOutput := ui.NewSignal[*generatedQR](nil)
	genErr := ui.NewSignal("")
	copiedImg := ui.NewSignal(false)

	// Decode mode state
	decodePhoto := ui.NewSignal[*decodedPhoto](nil)
	decodeText := ui.NewSignal("")
	decodeErr := ui.NewSignal("")
	decodeBusy := ui.NewSignal(false)
	copiedText := ui.NewSignal(false)

	var (
		closed         bool
		decodeReqID    uint64
		cancelStatus   func()
		cancelCopyImg  func()
		cancelCopyText func()
	)

	setStatus := func(msg string, autoClear bool) {
		if cancelStatus != nil {
			cancelStatus()
			cancelStatus = nil
		}
		statusText.Set(msg)
		if autoClear && msg != "" {
			cancelStatus = ctx.After(1500*time.Millisecond, func() {
				if !closed {
					statusText.Set("")
				}
			})
		}
	}

	ui.OnCleanup(func() {
		closed = true
		if cancelStatus != nil {
			cancelStatus()
		}
		if cancelCopyImg != nil {
			cancelCopyImg()
		}
		if cancelCopyText != nil {
			cancelCopyText()
		}
	})

	regenerate := func() {
		raw := strings.TrimSpace(inputText.Peek())
		copiedImg.Set(false)
		if raw == "" {
			qrOutput.Set(nil)
			genErr.Set("")
			return
		}
		level := RecoveryLevel(levelIdx.Peek())
		size := SizeForIndex(sizeIdx.Peek())
		pngBytes, err := GeneratePNG(raw, level, size)
		if err != nil {
			qrOutput.Set(nil)
			genErr.Set(err.Error())
			return
		}
		bmp, err := ui.DecodeBitmapScaled(pngBytes, 512)
		if err != nil {
			qrOutput.Set(nil)
			genErr.Set("生成二维码预览失败")
			return
		}
		genErr.Set("")
		qrOutput.Set(&generatedQR{
			png:    pngBytes,
			bitmap: bmp,
			size:   size,
			level:  level,
		})
	}

	clearGenerate := func() {
		inputText.Set("")
		qrOutput.Set(nil)
		genErr.Set("")
		copiedImg.Set(false)
		setStatus("", false)
	}

	copyQRImage := func() {
		out := qrOutput.Peek()
		if out == nil || f.opts.CopyImage == nil {
			return
		}
		if err := f.opts.CopyImage(out.png); err != nil {
			setStatus("复制图片失败", true)
			return
		}
		copiedImg.Set(true)
		setStatus("已复制图片", true)
		if cancelCopyImg != nil {
			cancelCopyImg()
		}
		cancelCopyImg = ctx.After(1500*time.Millisecond, func() {
			if !closed {
				copiedImg.Set(false)
			}
		})
	}

	saveQRImage := func() {
		out := qrOutput.Peek()
		if out == nil || f.opts.SaveFile == nil {
			return
		}
		defaultName := fmt.Sprintf("qrcode-%d.png", out.size)
		f.opts.SaveFile(defaultName, out.png, func(savedPath string, err error) {
			if closed {
				return
			}
			if err != nil {
				setStatus("保存失败", true)
			} else if savedPath != "" {
				setStatus("已保存 PNG", true)
			}
		})
	}

	clearDecode := func() {
		decodeReqID++
		decodeBusy.Set(false)
		decodePhoto.Set(nil)
		decodeText.Set("")
		decodeErr.Set("")
		copiedText.Set(false)
		setStatus("", false)
	}

	startDecode := func(photo feature.ImageAttachment) {
		if closed {
			return
		}
		modeIdx.Set(modeDecode)
		decodeReqID++
		myID := decodeReqID
		decodeBusy.Set(true)
		decodeText.Set("")
		decodeErr.Set("")
		copiedText.Set(false)
		setStatus("", false)

		go func() {
			var (
				decoded string
				raw     []byte
				err     error
			)
			if len(photo.Data) > 0 {
				raw = photo.Data
				decoded, err = DecodeBytes(raw)
			} else if photo.SourcePath != "" {
				decoded, raw, err = DecodeFile(photo.SourcePath)
			} else {
				err = ErrInvalidImage
			}

			var bmp *ui.Bitmap
			if len(raw) > 0 {
				bmp, _ = ui.DecodeBitmapScaled(raw, 512)
			}

			ctx.Post(func() {
				if closed || myID != decodeReqID {
					return
				}
				decodeBusy.Set(false)
				if bmp != nil {
					decodePhoto.Set(&decodedPhoto{bitmap: bmp, name: photo.Name})
				} else {
					decodePhoto.Set(nil)
				}
				if err != nil {
					decodeText.Set("")
					decodeErr.Set(err.Error())
					return
				}
				decodeErr.Set("")
				decodeText.Set(decoded)
			})
		}()
	}

	dropFiles := func(paths []string) {
		if len(paths) == 0 {
			return
		}
		if len(paths) > 1 {
			modeIdx.Set(modeDecode)
			decodeErr.Set("请一次选择一张图片")
			return
		}
		startDecode(feature.ImageAttachment{SourcePath: paths[0]})
	}

	pickFile := func() {
		if f.opts.PickFile == nil {
			return
		}
		f.opts.PickFile(func(paths []string, err error) {
			if closed {
				return
			}
			if err != nil {
				decodeErr.Set("选择图片失败")
				return
			}
			if len(paths) > 0 {
				dropFiles(paths)
			}
		})
	}

	pasteImage := func() {
		data := ctx.Clipboard().Data(transfer.FileList, transfer.PNG)
		if paths, err := data.Files(); err == nil && len(paths) > 0 {
			dropFiles(paths)
			return
		}
		if raw, err := data.Read(transfer.PNG); err == nil && len(raw) > 0 {
			startDecode(feature.ImageAttachment{Data: raw, Name: "剪贴板图片"})
			return
		}
		if modeIdx.Peek() == modeDecode {
			decodeErr.Set("剪贴板中没有图片")
		}
	}

	copyDecodedText := func() {
		val := decodeText.Peek()
		if val == "" || f.opts.CopyText == nil {
			return
		}
		if err := f.opts.CopyText(val); err != nil {
			setStatus("复制文本失败", true)
			return
		}
		copiedText.Set(true)
		setStatus("已复制文本", true)
		if cancelCopyText != nil {
			cancelCopyText()
		}
		cancelCopyText = ctx.After(1500*time.Millisecond, func() {
			if !closed {
				copiedText.Set(false)
			}
		})
	}

	if host.SetPasteHandler != nil {
		host.SetPasteHandler(func() {
			if modeIdx.Peek() == modeDecode {
				pasteImage()
			}
		})
		ui.OnCleanup(func() { host.SetPasteHandler(nil) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyV, func() {
		if modeIdx.Peek() == modeDecode {
			pasteImage()
		}
	})

	// Watch generate inputs after initial mount.
	lastInput := initialText
	ui.Watch(inputText.Get, func(next, _ string) {
		if next == lastInput {
			return
		}
		lastInput = next
		regenerate()
	})
	lastLevel := int(DefaultLevel)
	ui.Watch(levelIdx.Get, func(next, _ int) {
		if next == lastLevel {
			return
		}
		lastLevel = next
		regenerate()
	})
	lastSize := DefaultSizeIndex
	ui.Watch(sizeIdx.Get, func(next, _ int) {
		if next == lastSize {
			return
		}
		lastSize = next
		regenerate()
	})

	// Bridge text typed into the top launcher bar into Generate mode.
	if host.Query != nil {
		ui.Watch(host.Query.Get, func(q, _ string) {
			trimmed := strings.TrimSpace(q)
			if trimmed == "" || trimmed == strings.TrimSpace(inputText.Peek()) {
				return
			}
			modeIdx.Set(modeGenerate)
			inputText.Set(trimmed)
		})
	}

	if initialPhoto != nil {
		startDecode(*initialPhoto)
	} else if initialText != "" {
		regenerate()
	}

	ui.Column().Style(qrPanelStyle).OnFileDrop(dropFiles).Children(func() {
		ui.Row().Style(qrTopBarStyle).Children(func() {
			ui.Segmented(modeIdx, "生成", "识别").Label("二维码模式")
			ui.Text(statusText).Label("操作状态").Style(qrStatusStyle)
		})

		ui.DynamicOn(modeIdx.Get, func(mode int) {
			if mode == modeDecode {
				ui.Row().Style(qrColumnsStyle).Children(func() {
					// Left card: image drop & preview
					ui.Column().Style(qrCardStyle).Children(func() {
						ui.Row().Style(qrCardHeaderStyle).Children(func() {
							ui.Text("图片").Style(qrCardTitleStyle)
							ui.Text(func() string {
								if decodeBusy.Get() {
									return "正在识别…"
								}
								return "支持拖入或 ⌘V 粘贴"
							}).Style(qrMetaHintStyle)
						})

						ui.Column().Style(qrPreviewFrameStyle).Children(func() {
							ui.DynamicOn(decodePhoto.Get, func(photo *decodedPhoto) {
								if photo == nil || photo.bitmap == nil {
									ui.Text("拖入、粘贴或选择二维码图片").Style(qrPlaceholderStyle)
									return
								}
								ui.Image(photo.bitmap).Fit(ui.Contain).Style(s.Of(s.Width(s.Fill), s.Height(0), s.Grow(1)))
							})
						})

						ui.Row().Style(qrActionRowStyle).Children(func() {
							ui.Row().Style(qrBtnGroupStyle).Children(func() {
								ui.Button("选择图片…").
									Label("选择二维码图片").
									Disabled(func() bool { return decodeBusy.Get() || f.opts.PickFile == nil }).
									Style(theme.ButtonSecondaryCompactStyle).
									OnClick(pickFile)
								ui.Button("粘贴").
									Label("粘贴图片").
									Disabled(decodeBusy.Get).
									Style(theme.ButtonSecondaryCompactStyle).
									OnClick(pasteImage)
							})
							ui.Button("清空").
								Label("清空识别").
								Disabled(func() bool {
									return decodePhoto.Get() == nil && decodeText.Get() == "" && decodeErr.Get() == ""
								}).
								Style(theme.ButtonSecondaryCompactStyle).
								OnClick(clearDecode)
						})
					})

					// Right card: decoded text result
					ui.Column().Style(qrCardStyle).Children(func() {
						ui.Row().Style(qrCardHeaderStyle).Children(func() {
							ui.Text("识别结果").Style(qrCardTitleStyle)
							ui.PrimaryButton(func() string {
								if copiedText.Get() {
									return "已复制"
								}
								return "复制文本"
							}).
								Label("复制识别文本").
								Disabled(func() bool { return decodeText.Get() == "" || f.opts.CopyText == nil }).
								Style(theme.ButtonPrimaryCompactStyle).
								OnClick(copyDecodedText)
						})

						ui.Box().Label("识别结果区域").Style(qrResultBoxStyle).Children(func() {
							ui.Show(func() bool { return decodeErr.Get() != "" }, func() {
								ui.Box().Style(qrErrorBoxStyle).Children(func() {
									ui.Text(decodeErr).Label("识别错误提示").Style(qrErrorTextStyle)
								})
							})
							ui.Show(func() bool { return decodeErr.Get() == "" && decodeText.Get() != "" }, func() {
								ui.Text(decodeText).Label("识别文本").Style(qrResultTextStyle)
							})
							ui.Show(func() bool { return decodeErr.Get() == "" && decodeText.Get() == "" }, func() {
								ui.Text(func() string {
									if decodeBusy.Get() {
										return "正在解析二维码…"
									}
									return "识别结果将显示在这里"
								}).Style(qrPlaceholderStyle)
							})
						})
					})
				})
				return
			}

			// Generate mode
			ui.Row().Style(qrColumnsStyle).Children(func() {
				// Left card: text input + compact options
				ui.Column().Style(qrCardStyle).Children(func() {
					ui.Row().Style(qrCardHeaderStyle).Children(func() {
						ui.Text("内容").Style(qrCardTitleStyle)
						ui.Text(func() string {
							trimmed := strings.TrimSpace(inputText.Get())
							if trimmed == "" {
								return "文本 / 网址 / 联系方式"
							}
							return fmt.Sprintf("%d 字", utf8.RuneCountInString(trimmed))
						}).Style(qrMetaHintStyle)
					})

					ui.TextArea(inputText).
						Placeholder("输入文本、网址或联系方式…").
						OnSubmit(regenerate).
						Label("二维码内容输入").
						Style(qrTextAreaStyle)

					ui.Row().Style(qrOptionRowStyle).Children(func() {
						ui.Text("纠错").Style(qrOptionLabelStyle)
						ui.Segmented(levelIdx, "L", "M", "Q", "H").Label("纠错级别")
					})

					ui.Row().Style(qrOptionRowStyle).Children(func() {
						ui.Text("尺寸").Style(qrOptionLabelStyle)
						ui.Segmented(sizeIdx, "256", "512", "1024").Label("二维码尺寸")
					})

					ui.Row().Style(qrActionRowStyle).Children(func() {
						ui.Button("清空").
							Label("清空内容").
							Disabled(func() bool { return strings.TrimSpace(inputText.Get()) == "" }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(clearGenerate)
						ui.Button("重新生成").
							Label("重新生成二维码").
							Disabled(func() bool { return strings.TrimSpace(inputText.Get()) == "" }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(func() {
								regenerate()
								if qrOutput.Peek() != nil {
									setStatus("已重新生成", true)
								}
							})
					})
				})

				// Right card: QR preview + Copy/Save
				ui.Column().Style(qrCardStyle).Children(func() {
					ui.Row().Style(qrCardHeaderStyle).Children(func() {
						ui.Text("二维码").Style(qrCardTitleStyle)
						ui.Text(func() string {
							out := qrOutput.Get()
							if out == nil {
								return ""
							}
							return fmt.Sprintf("%d×%d · %s", out.size, out.size, out.level.Label())
						}).Style(qrMetaHintStyle)
					})

					ui.Column().Style(qrPreviewFrameStyle).Children(func() {
						ui.Show(func() bool { return genErr.Get() != "" }, func() {
							ui.Box().Style(qrErrorBoxStyle).Children(func() {
								ui.Text(genErr).Label("生成错误提示").Style(qrErrorTextStyle)
							})
						})
						ui.Show(func() bool { return genErr.Get() == "" }, func() {
							ui.DynamicOn(qrOutput.Get, func(out *generatedQR) {
								if out == nil || out.bitmap == nil {
									ui.Text("输入内容后自动生成二维码").Style(qrPlaceholderStyle)
									return
								}
								ui.Image(out.bitmap).Fit(ui.Contain).Style(s.Of(s.Width(s.Fill), s.Height(0), s.Grow(1)))
							})
						})
					})

					ui.Row().Style(qrActionRowStyle).Children(func() {
						ui.Button(func() string {
							if copiedImg.Get() {
								return "已复制"
							}
							return "复制图片"
						}).
							Label("复制二维码图片").
							Disabled(func() bool { return qrOutput.Get() == nil || f.opts.CopyImage == nil }).
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(copyQRImage)

						ui.PrimaryButton("保存 PNG").
							Label("保存二维码 PNG").
							Disabled(func() bool { return qrOutput.Get() == nil || f.opts.SaveFile == nil }).
							Style(theme.ButtonPrimaryCompactStyle).
							OnClick(saveQRImage)
					})
				})
			})
		})
	})
}

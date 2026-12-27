package imgcompressfeature

import (
	"context"
	"fmt"
	"slices"
	"strings"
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
		s.Padding(theme.SpaceXL, theme.Space4XL),
		s.Gap(theme.SpaceLG),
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
	icEmptyBtnRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceLG))

	icToolbarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(theme.SpaceMD),
		s.Width(s.Fill),
	)
	icSummaryTextStyle = s.Of(
		s.FontSize(theme.FontSizeSub),
		s.FontWeight(s.Medium),
		s.FontFeatures("tnum"),
		s.TextColor(theme.TextSecondary),
		s.Grow(1),
		s.MinWidth(0),
		s.SingleLine(true),
	)
	icActionsStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))

	icListContainerStyle = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.Height(0),
		s.Overflow(s.Scroll),
	)
	icItemRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, 0),
		s.Gap(theme.SpaceXL),
		s.NoShrink(true),
	)
	icThumbFrameStyle = s.Of(
		s.Width(theme.IconSizeRow),
		s.Height(theme.IconSizeRow),
		s.NoShrink(true),
		s.Radius(theme.RadiusSM),
		s.Overflow(s.Clip),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	icThumbFillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	icItemBodyStyle  = s.Of(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(theme.SpaceXS))
	icItemNameStyle  = s.Of(s.FontSize(theme.FontSizeControl), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary), s.SingleLine(true))
	icItemMetaStyle  = s.Of(s.FontSize(theme.FontSizeMeta), s.FontFeatures("tnum"), s.TextColor(theme.TextMuted), s.SingleLine(true))
	icItemSavedStyle = s.Of(s.FontSize(theme.FontSizeMeta), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.SuccessText), s.NoShrink(true))
	icItemErrStyle   = s.Of(s.FontSize(theme.FontSizeMeta), s.TextColor(theme.DangerText), s.SingleLine(true))

	icSizeStyle   = s.Of(icItemMetaStyle, s.TextColor(theme.TextSecondary), s.NoShrink(true))
	icResultStyle = s.Of(icItemSavedStyle, s.MinWidth(theme.BtnMinWidthList), s.TextAlign(s.End))

	icConfirmBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceXL),
		s.Gap(theme.SpaceMD),
		s.Radius(theme.RadiusMD),
		s.Background(theme.BgBannerWarn),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	icConfirmTextStyle = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextPrimary), s.Grow(1), s.MinWidth(0))

	icFooterAreaStyle = s.Of(
		s.Width(s.Fill),
		s.Gap(theme.SpaceSM),
		s.NoShrink(true),
	)
	icBottomBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(theme.SpaceXL),
		s.Width(s.Fill),
	)
	icStatusStyle = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.TextAlign(s.Center), s.Width(s.Fill), s.SingleLine(true))
)

func batchItemsEqual(a, b []BatchItem) bool {
	return slices.EqualFunc(a, b, BatchItem.Equal)
}

// RenderView renders the zero-config automatic lossless batch image compressor panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()
	var seq uint64
	nextID := func() string {
		seq++
		return fmt.Sprintf("img-%d", seq)
	}

	ctx, cancel := context.WithCancel(context.Background())
	if !host.Detached {
		f.CancelBatch()
		f.setCancel(cancel)
	}
	itemsSig := ui.NewSignalFunc([]BatchItem(nil), batchItemsEqual)
	confirmOverwrite := ui.NewSignal(false)
	statusMsg := ui.NewSignal("")
	copiedID := ui.NewSignal("")

	var cancelCopyTimer func()
	ui.OnCleanup(func() {
		cancel()
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
	})

	enqueue := func(inputs []feature.ImageAttachment) {
		if len(inputs) == 0 {
			return
		}
		rows := make([]BatchItem, len(inputs))
		for index, input := range inputs {
			rows[index] = loadingItem(nextID(), input)
		}
		current := itemsSig.Peek()
		offset := len(current)
		itemsSig.Set(append(slices.Clone(current), rows...))
		confirmOverwrite.Set(false)
		statusMsg.Set("")
		f.pool.submit(ctx, rows, inputs, c.Post, func(index int, result BatchItem) {
			updated := slices.Clone(itemsSig.Peek())
			updated[offset+index] = result
			itemsSig.Set(updated)
		})
	}
	enqueue(host.InitialInput.Attachments())

	appendPaths := func(paths []string) {
		var inputs []feature.ImageAttachment
		for _, path := range paths {
			if IsSupportedImagePath(path) {
				inputs = append(inputs, feature.ImageAttachment{SourcePath: path})
			}
		}
		if len(inputs) == 0 {
			statusMsg.Set("未找到支持的图片文件（PNG / JPEG / GIF）")
			return
		}
		enqueue(inputs)
	}

	pasteFromClipboard := func() {
		data := c.Clipboard().Data(transfer.FileList, transfer.PNG)
		if files, err := data.Files(); err == nil && len(files) > 0 {
			var imgFiles []string
			for _, p := range files {
				if IsSupportedImagePath(p) {
					imgFiles = append(imgFiles, p)
				}
			}
			if len(imgFiles) > 0 {
				appendPaths(imgFiles)
				return
			}
		}
		if pngBytes, err := data.Read(transfer.PNG); err == nil && len(pngBytes) > 0 {
			enqueue([]feature.ImageAttachment{{Data: pngBytes}})
			return
		}
		statusMsg.Set("剪贴板中未检测到图片")
	}

	chooseFiles := func() {
		if f.pickFiles == nil {
			statusMsg.Set("当前环境不支持文件选择对话框")
			return
		}
		batch := ctx
		f.pickFiles(func(paths []string, err error) {
			if batch.Err() != nil {
				return
			}
			if err != nil {
				statusMsg.Set("选择文件失败：" + err.Error())
				return
			}
			if len(paths) == 0 {
				return
			}
			appendPaths(paths)
		})
	}

	hasOutput := func(it BatchItem) bool {
		return (it.Status == StatusCompressed || it.Status == StatusUnchanged) && len(it.OutputData) > 0
	}
	canOverwrite := func(it BatchItem) bool {
		return hasOutput(it) && it.Status == StatusCompressed && !it.Overwritten && it.SourcePath != ""
	}

	validItems := func(items []BatchItem) []BatchItem {
		out := make([]BatchItem, 0, len(items))
		for _, it := range items {
			if hasOutput(it) {
				out = append(out, it)
			}
		}
		return out
	}

	executeOverwrite := func() {
		confirmOverwrite.Set(false)
		cur := slices.Clone(itemsSig.Peek())
		var (
			okCount   int
			failCount int
			lastErr   string
		)
		for i := range cur {
			it := &cur[i]
			if !canOverwrite(*it) {
				continue
			}
			if err := OverwriteFileAtomic(it.SourcePath, it.OutputData); err != nil {
				failCount++
				lastErr = err.Error()
				continue
			}
			it.Overwritten = true
			okCount++
		}
		itemsSig.Set(cur)
		switch {
		case okCount > 0 && failCount == 0:
			statusMsg.Set(fmt.Sprintf("已覆盖 %d 个原文件", okCount))
		case okCount > 0 && failCount > 0:
			statusMsg.Set(fmt.Sprintf("已覆盖 %d 个，失败 %d 个（%s）", okCount, failCount, lastErr))
		case failCount > 0:
			statusMsg.Set("覆盖原文件失败：" + lastErr)
		default:
			statusMsg.Set("没有可覆盖的已压缩原文件")
		}
	}

	saveAs := func() {
		batch := ctx
		confirmOverwrite.Set(false)
		valid := validItems(itemsSig.Peek())
		if len(valid) == 0 {
			return
		}
		if len(valid) == 1 {
			if f.saveFile == nil {
				statusMsg.Set("当前环境不支持保存文件对话框")
				return
			}
			it := valid[0]
			defaultName := SuggestOutputName(it.Name, it.Ext)
			dataCopy := slices.Clone(it.OutputData)
			f.saveFile(defaultName, dataCopy, func(savedPath string, err error) {
				if batch.Err() != nil {
					return
				}
				if err != nil {
					statusMsg.Set("保存失败：" + err.Error())
					return
				}
				if savedPath == "" {
					return
				}
				statusMsg.Set("已另存为：" + savedPath)
			})
			return
		}

		if f.pickDirectory == nil {
			statusMsg.Set("当前环境不支持选择保存目录")
			return
		}
		snapshot := slices.Clone(valid)
		f.pickDirectory(func(dir string, err error) {
			if batch.Err() != nil {
				return
			}
			if err != nil {
				statusMsg.Set("选择目录失败：" + err.Error())
				return
			}
			if strings.TrimSpace(dir) == "" {
				return
			}
			n, saveErr := SaveItemsToDir(dir, snapshot)
			if saveErr != nil {
				statusMsg.Set(fmt.Sprintf("已保存 %d 个，部分失败：%s", n, saveErr.Error()))
				return
			}
			statusMsg.Set(fmt.Sprintf("已另存 %d 个文件", n))
		})
	}

	copyImage := func(it BatchItem) {
		pngBytes, err := ToClipboardPNG(it.OutputData, it.Format)
		if err != nil {
			statusMsg.Set("转换剪贴板图片失败")
			return
		}
		if f.copyImage == nil || f.copyImage(pngBytes) != nil {
			statusMsg.Set("写入剪贴板失败")
			return
		}
		copiedID.Set(it.ID)
		statusMsg.Set("")
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
		cancelCopyTimer = c.After(1500*time.Millisecond, func() {
			if ctx.Err() == nil {
				copiedID.Set("")
			}
		})
	}

	clearAll := func() {
		cancel()
		ctx, cancel = context.WithCancel(context.Background())
		f.setCancel(cancel)
		copiedID.Set("")
		itemsSig.Set(nil)
		confirmOverwrite.Set(false)
		statusMsg.Set("")
	}

	type batchSummary struct {
		status, savings              string
		valid, overwritable, pending int
	}
	summary := ui.NewMemo(func() batchSummary {
		items := itemsSig.Get()
		var result batchSummary
		var origTotal, outTotal, optimized int
		for _, it := range items {
			if it.Status == StatusLoading {
				result.pending++
				continue
			}
			if !hasOutput(it) {
				continue
			}
			if canOverwrite(it) {
				result.overwritable++
			}
			result.valid++
			origTotal += it.OrigBytes
			outTotal += it.OutBytes
			if it.Status == StatusCompressed {
				optimized++
			}
		}
		if result.pending > 0 {
			result.status = fmt.Sprintf("压缩中 %d/%d", len(items)-result.pending, len(items))
			return result
		}
		result.status = fmt.Sprintf("已优化 %d 张", optimized)
		if optimized == 0 {
			result.status = "无需压缩"
		} else {
			result.savings = fmt.Sprintf("共减少 %s (%s)", FormatByteSize(origTotal-outTotal), FormatSavedPercent(origTotal, outTotal))
		}
		if failed := len(items) - result.valid; failed > 0 {
			result.status = fmt.Sprintf("完成 %d 张 · 失败 %d 张", result.valid, failed)
		}
		return result
	})
	copyButton := func(it BatchItem, title, label string) {
		ui.Button(func() string {
			if copiedID.Get() == it.ID {
				return "已复制"
			}
			return title
		}).Label(label).Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { copyImage(it) })
	}

	ui.Column().
		Style(icPanelStyle).
		OnFileDrop(func(files []string) {
			appendPaths(files)
		}).
		Children(func() {
			ui.Show(func() bool { return len(itemsSig.Get()) == 0 }, func() {
				ui.Column().Style(icEmptyCardStyle).Children(func() {
					ui.Text("拖入图片即可压缩").Style(icEmptyTitleStyle)
					ui.Row().Style(icEmptyBtnRow).Children(func() {
						ui.PrimaryButton("选择文件…").
							Label("选择图片文件").
							Style(theme.ButtonPrimaryCompactStyle).
							OnClick(chooseFiles)
						ui.Button("粘贴剪贴板").
							Label("粘贴剪贴板图片").
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(pasteFromClipboard)
					})
					ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
						ui.Text(statusMsg).Style(icStatusStyle)
					})
				})
			}, func() {
				ui.Row().Style(icToolbarStyle).Children(func() {
					ui.Text(func() string { return fmt.Sprintf("%d 张图片", len(itemsSig.Get())) }).Style(icSummaryTextStyle)
					ui.Row().Style(icActionsStyle).Children(func() {
						ui.Button("添加文件").
							Label("添加更多图片").
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(chooseFiles)
						ui.Button("清空").
							Label("清空列表").
							Style(theme.ButtonSecondaryCompactStyle).
							OnClick(clearAll)
					})
				})

				// Scrollable batch result list
				ui.Column().Style(icListContainerStyle).Children(func() {
					ui.For(itemsSig, func(it BatchItem) string { return it.ID }, func(it BatchItem) {
						ui.Row().Style(icItemRowStyle).Children(func() {
							renderBatchRow(it)
							if hasOutput(it) {
								ui.Show(func() bool { return summary.Get().valid > 1 }, func() { copyButton(it, "复制", "复制 "+it.Name) })
							}
						})
					})
				})

				// Unified bottom action area (with inline overwrite confirmation)
				ui.Divider().Style(theme.DividerStyle)
				ui.Column().Style(icFooterAreaStyle).Children(func() {
					ui.Show(confirmOverwrite, func() {
						ui.Row().Style(icConfirmBarStyle).Children(func() {
							ui.Text(func() string {
								n := summary.Get().overwritable
								return fmt.Sprintf("确认覆盖 %d 个原文件？此操作无法撤销。", n)
							}).Label("覆盖确认提示").Style(icConfirmTextStyle)
							ui.Row().Style(icActionsStyle).Children(func() {
								ui.Button("取消").
									Label("取消覆盖").
									Style(theme.ButtonSecondaryCompactStyle).
									OnClick(func() { confirmOverwrite.Set(false) })
								ui.Button("确认覆盖").
									Label("确认覆盖原文件").
									Style(theme.ButtonDangerCompactStyle).
									OnClick(executeOverwrite)
							})
						})
					}, func() {
						ui.Row().Style(icBottomBarStyle).Children(func() {
							ui.Text(func() string {
								if msg := statusMsg.Get(); msg != "" {
									return msg
								}
								return summary.Get().status
							}).Label("压缩状态").Style(icSummaryTextStyle)
							ui.Text(func() string { return summary.Get().savings }).Style(icItemSavedStyle)
							ui.Row().Style(icActionsStyle).Children(func() {
								ui.Show(func() bool { return summary.Get().valid == 1 }, func() {
									copyButton(validItems(itemsSig.Peek())[0], "复制图片", "复制图片")
								})
								ui.Show(func() bool { return summary.Get().pending == 0 && summary.Get().overwritable > 0 }, func() {
									ui.Button("覆盖原文件").
										Label("覆盖原文件").
										Style(theme.ButtonDangerCompactStyle).
										OnClick(func() { confirmOverwrite.Set(true) })
								})
								ui.PrimaryButton(func() string {
									if summary.Get().valid > 1 {
										return "批量另存为"
									}
									return "图片另存为"
								}).Label("另存为").
									Disabled(func() bool { return summary.Get().valid == 0 }).
									Style(theme.ButtonPrimaryCompactStyle).
									OnClick(saveAs)
							})
						})
					})
				})
			})
		})
}

func renderBatchRow(it BatchItem) {
	ui.Box().Style(icThumbFrameStyle).Children(func() {
		if it.Thumb != nil {
			ui.Image(it.Thumb).Fit(ui.Cover).Style(icThumbFillStyle)
		}
	})
	ui.Column().Style(icItemBodyStyle).Children(func() {
		ui.Text(it.Name).Style(icItemNameStyle)
		if it.Status == StatusLoading {
			return
		}
		if it.Status == StatusFailed {
			ui.Text(it.ErrMsg).Style(icItemErrStyle)
			return
		}
		meta := fmt.Sprintf("%d×%d", it.Width, it.Height)
		if it.Overwritten {
			meta += " · 已覆盖"
		} else if it.Status == StatusCompressed {
			meta += " · 已压缩"
		}
		ui.Text(meta).Style(icItemMetaStyle)
	})
	switch it.Status {
	case StatusLoading:
		ui.Text("压缩中…").Style(icResultStyle, s.TextColor(theme.TextSecondary))
	case StatusCompressed:
		ui.Text(FormatByteSize(it.OrigBytes) + " → " + FormatByteSize(it.OutBytes)).Style(icSizeStyle)
		ui.Text(FormatSavedPercent(it.OrigBytes, it.OutBytes)).Style(icResultStyle)
	case StatusUnchanged:
		ui.Text(FormatByteSize(it.OrigBytes)).Style(icSizeStyle)
		ui.Text("无需压缩").Style(icResultStyle, s.TextColor(theme.TextSecondary))
	default:
		ui.Text("压缩失败").Style(icItemErrStyle)
	}
}

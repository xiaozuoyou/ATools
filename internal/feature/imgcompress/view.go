package imgcompressfeature

import (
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

	icSummaryRowStyle = s.Of(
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
	icHeaderActionsStyle = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))

	icListContainerStyle = s.Of(
		s.Width(s.Fill),
		s.Grow(1),
		s.Height(0),
		s.Gap(theme.SpaceSM),
		s.Overflow(s.Scroll),
	)
	icItemRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Width(s.Fill),
		s.Padding(theme.SpaceMD, theme.SpaceXL),
		s.Gap(theme.SpaceXL),
		s.Radius(theme.RadiusMD),
		s.Background(theme.BgSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	icThumbFrameStyle = s.Of(
		s.Width(44),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(theme.RadiusSM),
		s.Overflow(s.Clip),
		s.Background(theme.BgResultField),
		s.BorderWidth(1),
		s.BorderColor(theme.BorderSubtle),
	)
	icThumbFillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	icItemBodyStyle  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(theme.SpaceXS))
	icItemNameStyle  = s.Of(s.FontSize(theme.FontSizeControl), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.SingleLine(true))
	icItemMetaRow    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(theme.SpaceMD))
	icItemMetaStyle  = s.Of(s.FontSize(theme.FontSizeMeta), s.FontFeatures("tnum"), s.TextColor(theme.TextMuted), s.SingleLine(true))
	icItemSavedStyle = s.Of(s.FontSize(theme.FontSizeMeta), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(theme.SuccessText), s.NoShrink(true))
	icItemErrStyle   = s.Of(s.FontSize(theme.FontSizeMeta), s.TextColor(theme.DangerText), s.SingleLine(true))

	icBadgeCompressed = s.Of(
		s.Padding(theme.SpaceXS/2, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.SuccessBg),
		s.NoShrink(true),
	)
	icBadgeCompressedText = s.Of(s.FontSize(theme.FontSizeMicro), s.FontWeight(s.Medium), s.TextColor(theme.SuccessText))
	icBadgeUnchanged      = s.Of(
		s.Padding(theme.SpaceXS/2, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgSurfaceSubtle),
		s.NoShrink(true),
	)
	icBadgeUnchangedText = s.Of(s.FontSize(theme.FontSizeMicro), s.FontWeight(s.Medium), s.TextColor(theme.TextMuted))
	icBadgeFailed        = s.Of(
		s.Padding(theme.SpaceXS/2, theme.SpaceMD),
		s.Radius(theme.RadiusSM),
		s.Background(theme.BgDangerHover),
		s.NoShrink(true),
	)
	icBadgeFailedText = s.Of(s.FontSize(theme.FontSizeMicro), s.FontWeight(s.Medium), s.TextColor(theme.DangerText))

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
		s.Justify(s.Center),
		s.Gap(theme.SpaceLG),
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

	var initItems []BatchItem
	if host.InitialInput != nil {
		for _, att := range host.InitialInput.Attachments() {
			initItems = append(initItems, CompressAttachment(nextID(), att))
		}
	}

	itemsSig := ui.NewSignalFunc(initItems, batchItemsEqual)
	confirmOverwrite := ui.NewSignal(false)
	statusMsg := ui.NewSignal("")
	copied := ui.NewSignal(false)

	var (
		cleaned         bool
		cancelCopyTimer func()
	)
	ui.OnCleanup(func() {
		cleaned = true
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
	})

	appendPaths := func(paths []string) {
		var added []BatchItem
		for _, p := range paths {
			if !IsSupportedImagePath(p) {
				continue
			}
			added = append(added, CompressFilePath(nextID(), p))
		}
		if len(added) == 0 {
			statusMsg.Set("未找到支持的图片文件（PNG / JPEG / GIF）")
			return
		}
		itemsSig.Update(func(cur []BatchItem) []BatchItem {
			return append(slices.Clone(cur), added...)
		})
		confirmOverwrite.Set(false)
		statusMsg.Set("")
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
			item := CompressAttachment(nextID(), feature.ImageAttachment{
				Data: pngBytes,
				Name: "剪贴板图片.png",
			})
			itemsSig.Update(func(cur []BatchItem) []BatchItem {
				return append(slices.Clone(cur), item)
			})
			confirmOverwrite.Set(false)
			statusMsg.Set("")
			return
		}
		statusMsg.Set("剪贴板中未检测到图片")
	}

	chooseFiles := func() {
		if f.pickFiles == nil {
			statusMsg.Set("当前环境不支持文件选择对话框")
			return
		}
		f.pickFiles(func(paths []string, err error) {
			if cleaned {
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

	overwritableCount := func(items []BatchItem) int {
		n := 0
		for _, it := range items {
			if it.Status == StatusCompressed && !it.Overwritten && it.SourcePath != "" {
				n++
			}
		}
		return n
	}

	validItems := func(items []BatchItem) []BatchItem {
		out := make([]BatchItem, 0, len(items))
		for _, it := range items {
			if it.Status != StatusFailed && len(it.OutputData) > 0 {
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
			savedSum  int
			lastErr   string
		)
		for i := range cur {
			it := &cur[i]
			if it.Status != StatusCompressed || it.Overwritten || it.SourcePath == "" {
				continue
			}
			if err := OverwriteFileAtomic(it.SourcePath, it.OutputData); err != nil {
				failCount++
				lastErr = err.Error()
				continue
			}
			savedSum += it.SavedBytes()
			it.Overwritten = true
			okCount++
		}
		itemsSig.Set(cur)
		switch {
		case okCount > 0 && failCount == 0:
			statusMsg.Set(fmt.Sprintf("已覆盖 %d 个原文件，共节省 %s", okCount, FormatByteSize(savedSum)))
		case okCount > 0 && failCount > 0:
			statusMsg.Set(fmt.Sprintf("已覆盖 %d 个，失败 %d 个（%s）", okCount, failCount, lastErr))
		case failCount > 0:
			statusMsg.Set("覆盖原文件失败：" + lastErr)
		default:
			statusMsg.Set("没有可覆盖的已压缩原文件")
		}
	}

	saveAs := func() {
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
			if cleaned {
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
			statusMsg.Set(fmt.Sprintf("已另存 %d 个文件到 %s", n, dir))
		})
	}

	copySingleImage := func() {
		valid := validItems(itemsSig.Peek())
		if len(valid) != 1 {
			return
		}
		it := valid[0]
		pngBytes, err := ToClipboardPNG(it.OutputData, it.Format)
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
		copied.Set(true)
		statusMsg.Set("已复制图片到剪贴板")
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
		cancelCopyTimer = c.After(1500*time.Millisecond, func() {
			if !cleaned {
				copied.Set(false)
			}
		})
	}

	clearAll := func() {
		itemsSig.Set(nil)
		confirmOverwrite.Set(false)
		statusMsg.Set("")
	}

	summaryText := ui.NewMemo(func() string {
		items := itemsSig.Get()
		if len(items) == 0 {
			return ""
		}
		var origTotal, outTotal, compressedCnt, failedCnt int
		for _, it := range items {
			if it.Status == StatusFailed {
				failedCnt++
				continue
			}
			origTotal += it.OrigBytes
			outTotal += it.OutBytes
			if it.Status == StatusCompressed {
				compressedCnt++
			}
		}
		saved := origTotal - outTotal
		if saved > 0 {
			return fmt.Sprintf("共 %d 张 · 已优化 %d 张 · 节省 %s (%s)",
				len(items), compressedCnt, FormatByteSize(saved), FormatSavedPercent(origTotal, outTotal))
		}
		if failedCnt > 0 {
			return fmt.Sprintf("共 %d 张 · 失败 %d 张", len(items), failedCnt)
		}
		return fmt.Sprintf("共 %d 张 · 无需压缩（已保留原图）", len(items))
	})

	ui.Column().
		Style(icPanelStyle).
		OnFileDrop(func(files []string) {
			appendPaths(files)
		}).
		Children(func() {
			ui.Show(func() bool { return len(itemsSig.Get()) == 0 }, func() {
				ui.Column().Style(icEmptyCardStyle).Children(func() {
					ui.Text("拖入图片、粘贴图片或选择文件（自动视觉无损压缩）").Style(icEmptyTitleStyle)
					ui.Row().Style(icEmptyBtnRow).Children(func() {
						ui.PrimaryButton("选择文件…").
							Label("选择图片文件").
							Style(theme.ButtonPrimaryActionStyle).
							OnClick(chooseFiles)
						ui.Button("粘贴剪贴板").
							Label("粘贴剪贴板图片").
							Style(theme.ButtonSecondaryActionStyle).
							OnClick(pasteFromClipboard)
					})
					ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
						ui.Text(statusMsg).Style(icStatusStyle)
					})
				})
			}, func() {
				// Top summary & add/clear bar
				ui.Row().Style(icSummaryRowStyle).Children(func() {
					ui.Text(summaryText).Label("压缩汇总").Style(icSummaryTextStyle)
					ui.Row().Style(icHeaderActionsStyle).Children(func() {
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
						renderBatchRow(it)
					})
				})

				// Unified bottom action area (with inline overwrite confirmation)
				ui.Column().Style(icFooterAreaStyle).Children(func() {
					ui.Show(confirmOverwrite, func() {
						ui.Row().Style(icConfirmBarStyle).Children(func() {
							ui.Text(func() string {
								n := overwritableCount(itemsSig.Get())
								return fmt.Sprintf("确认覆盖 %d 个原文件？原文件将被视觉无损压缩版本替换", n)
							}).Label("覆盖确认提示").Style(icConfirmTextStyle)
							ui.Row().Style(icHeaderActionsStyle).Children(func() {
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
					})

					ui.Row().Style(icBottomBarStyle).Children(func() {
						ui.Show(func() bool { return len(validItems(itemsSig.Get())) == 1 }, func() {
							ui.Button(func() string {
								if copied.Get() {
									return "已复制"
								}
								return "复制图片"
							}).
								Label("复制图片").
								Style(theme.ButtonSecondaryActionStyle).
								OnClick(copySingleImage)
						})

						ui.Button("覆盖原文件").
							Label("覆盖原文件").
							Disabled(func() bool { return overwritableCount(itemsSig.Get()) == 0 }).
							Style(theme.ButtonSecondaryActionStyle).
							OnClick(func() {
								if overwritableCount(itemsSig.Peek()) > 0 {
									confirmOverwrite.Set(true)
								}
							})

						ui.PrimaryButton("另存为…").
							Label("另存为").
							Disabled(func() bool { return len(validItems(itemsSig.Get())) == 0 }).
							Style(theme.ButtonPrimaryActionStyle).
							OnClick(saveAs)
					})

					ui.Show(func() bool { return statusMsg.Get() != "" }, func() {
						ui.Text(statusMsg).Label("操作反馈").Style(icStatusStyle)
					})
				})
			})
		})
}

func renderBatchRow(it BatchItem) {
	ui.Row().Style(icItemRowStyle).Children(func() {
		if it.Thumb != nil {
			ui.Box().Style(icThumbFrameStyle).Children(func() {
				ui.Image(it.Thumb).Fit(ui.Cover).Style(icThumbFillStyle)
			})
		}

		ui.Column().Style(icItemBodyStyle).Children(func() {
			ui.Text(it.Name).Style(icItemNameStyle)
			switch it.Status {
			case StatusCompressed:
				ui.Row().Style(icItemMetaRow).Children(func() {
					ui.Text(fmt.Sprintf("%d×%d · %s → %s",
						it.Width, it.Height, FormatByteSize(it.OrigBytes), FormatByteSize(it.OutBytes))).
						Style(icItemMetaStyle)
					ui.Text(FormatSavedPercent(it.OrigBytes, it.OutBytes)).Style(icItemSavedStyle)
				})
			case StatusUnchanged:
				ui.Text(fmt.Sprintf("%d×%d · %s（保留原文件）",
					it.Width, it.Height, FormatByteSize(it.OrigBytes))).
					Style(icItemMetaStyle)
			default:
				msg := it.ErrMsg
				if msg == "" {
					msg = "压缩失败"
				}
				ui.Text(msg).Style(icItemErrStyle)
			}
		})

		switch it.Status {
		case StatusCompressed:
			label := "已压缩"
			if it.Overwritten {
				label = "已覆盖"
			}
			ui.Box().Style(icBadgeCompressed).Children(func() {
				ui.Text(label).Style(icBadgeCompressedText)
			})
		case StatusUnchanged:
			ui.Box().Style(icBadgeUnchanged).Children(func() {
				ui.Text("无需压缩").Style(icBadgeUnchangedText)
			})
		default:
			ui.Box().Style(icBadgeFailed).Children(func() {
				ui.Text("失败").Style(icBadgeFailedText)
			})
		}
	})
}

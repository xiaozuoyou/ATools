package imgconvertfeature

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	compressor "atools/internal/feature/imgcompress"
	"atools/internal/theme"
)

var (
	bar      = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))
	caption  = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.SingleLine(true))
	flexible = s.Of(s.Grow(1), s.Width(0), s.MinWidth(0))
)

type batch struct {
	rows                   []*result
	valid, files, existing []result
}

func summarize(items []result) *batch {
	summary := &batch{}
	for index := range items {
		item := &items[index]
		summary.rows = append(summary.rows, item)
		if item.err != nil {
			continue
		}
		summary.valid = append(summary.valid, *item)
		if item.SourcePath == "" {
			continue
		}
		summary.files = append(summary.files, *item)
		if info, err := os.Lstat(filepath.Join(filepath.Dir(item.SourcePath), item.name)); err == nil && info.Mode().IsRegular() {
			summary.existing = append(summary.existing, *item)
		}
	}
	return summary
}

func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()
	ctx, closeView := context.WithCancel(context.Background())
	current := ui.NewSignal(&batch{})
	target := ui.NewSignal(0)
	busy := ui.NewSignal(false)
	confirm := ui.NewSignal(false)
	message := ui.NewSignal("")
	copied := ui.NewSignal[*result](nil)
	var stopTimer func()
	var cancelJob context.CancelFunc
	ui.OnCleanup(func() {
		closeView()
		if stopTimer != nil {
			stopTimer()
		}
	})

	var inputs []feature.ImageAttachment
	convert := func(added []feature.ImageAttachment, reset bool) {
		if cancelJob != nil {
			cancelJob()
		}
		confirm.Set(false)
		message.Set("")
		copied.Set(nil)
		if reset {
			current.Set(&batch{})
			inputs = nil
		}
		if len(added) == 0 {
			busy.Set(false)
			return
		}
		inputs = append(inputs, added...)
		offset := len(current.Peek().rows)
		pending := slices.Clone(inputs[offset:])
		format := []string{"png", "jpeg", "webp"}[target.Peek()]
		job, cancel := context.WithCancel(ctx)
		cancelJob = cancel
		busy.Set(true)
		go func() {
			items := convertBatch(job, pending, format)
			c.Post(func() {
				if job.Err() != nil {
					return
				}
				cancel()
				all := make([]result, 0, len(inputs))
				for _, row := range current.Peek().rows {
					all = append(all, *row)
				}
				for index, item := range items {
					inputs[offset+index] = item.ImageAttachment
				}
				current.Set(summarize(append(all, items...)))
				busy.Set(false)
			})
		}()
	}
	lastTarget := target.Peek()
	ui.Watch(target.Get, func(next, _ int) {
		if next != lastTarget {
			lastTarget = next
			convert(inputs, true)
		}
	})
	convert(host.InitialInput.Attachments(), true)
	addPaths := func(paths []string) {
		var added []feature.ImageAttachment
		for _, path := range paths {
			added = append(added, feature.ImageAttachment{Name: filepath.Base(path), SourcePath: path})
		}
		if len(added) > 0 {
			convert(added, false)
		}
	}
	paste := func() {
		data := c.Clipboard().Data(transfer.FileList, transfer.PNG)
		if files, err := data.Files(); err == nil && len(files) > 0 {
			addPaths(files)
			return
		}
		if raw, err := data.Read(transfer.PNG); err == nil && len(raw) > 0 {
			convert([]feature.ImageAttachment{{Name: "剪贴板图片.png", Data: slices.Clone(raw)}}, false)
			return
		}
		message.Set("剪贴板中没有图片")
	}
	ui.Shortcut(ui.Cmd, ui.KeyV, paste)
	choose := func() {
		if f.opts.PickFiles == nil {
			message.Set("无法选择文件")
			return
		}
		f.opts.PickFiles(func(paths []string, err error) {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				message.Set("选择文件失败")
				return
			}
			addPaths(paths)
		})
	}
	copyRow := func(item *result) {
		format := strings.TrimPrefix(filepath.Ext(item.name), ".")
		data, err := compressor.ToClipboardPNG(item.output, format)
		if err != nil || f.opts.CopyImage == nil || f.opts.CopyImage(data) != nil {
			message.Set("复制失败")
			return
		}
		copied.Set(item)
		message.Set("")
		if stopTimer != nil {
			stopTimer()
		}
		stopTimer = c.After(1500*time.Millisecond, func() { copied.Set(nil) })
	}
	save := func(items []result, dir string, overwrite bool) {
		confirm.Set(false)
		count, err := saveBatch(items, dir, overwrite)
		msg := fmt.Sprintf("已保存 %d 张", count)
		if err != nil {
			msg += fmt.Sprintf(" · 失败 %d 张：%v", len(items)-count, err)
		}
		message.Set(msg)
	}
	saveAs := func() {
		items := current.Peek().valid
		if len(items) == 1 && f.opts.SaveFile != nil {
			item := items[0]
			f.opts.SaveFile(item.name, item.output, func(path string, err error) {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					message.Set("保存失败")
				} else if path != "" {
					message.Set("已保存：" + filepath.Base(path))
				}
			})
		} else if f.opts.PickDirectory != nil {
			f.opts.PickDirectory(func(dir string, err error) {
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					message.Set("选择目录失败")
				} else if dir != "" {
					save(items, dir, false)
				}
			})
		} else {
			message.Set("无法打开保存对话框")
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG)).OnFileDrop(addPaths).Children(func() {
		ui.Row().Style(bar).Children(func() {
			ui.Text("转换为").Style(caption)
			ui.Segmented(target, "PNG", "JPEG", "WebP").Label("目标格式")
			ui.Box().Style(flexible)
			ui.Button("选择文件…").Style(theme.ButtonSecondaryCompactStyle).OnClick(choose)
			ui.Button("粘贴").Style(theme.ButtonSecondaryCompactStyle).OnClick(paste)
			ui.Button("清空").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { convert(nil, true) })
		})
		ui.Show(func() bool { return len(current.Get().rows) == 0 }, func() {
			ui.Column().Style(theme.CardStyle, s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(func() string {
					if busy.Get() {
						return "转换中…"
					}
					return "拖入图片或按 ⌘V 粘贴"
				}).Style(s.FontSize(theme.FontSizeBody), s.TextColor(theme.TextPrimary))
			})
		}, func() {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Overflow(s.Scroll)).Children(func() {
				ui.For(func() []*result { return current.Get().rows }, func(item *result) *result { return item }, func(item *result) {
					ui.Row().Style(bar, s.Padding(theme.SpaceMD, 0)).Children(func() {
						ui.Column().Style(flexible, s.Gap(theme.SpaceXS)).Children(func() {
							ui.Text(item.Name).Style(s.FontSize(theme.FontSizeControl), s.TextColor(theme.TextPrimary), s.SingleLine(true))
							if item.err != nil {
								ui.Text(item.err.Error()).Style(caption, s.TextColor(theme.DangerText))
								return
							}
							ui.Text(fmt.Sprintf("%s · %d×%d", strings.ToUpper(item.format), item.Width, item.Height)).Style(caption)
						})
						if item.err != nil {
							return
						}
						ui.Text(compressor.FormatByteSize(len(item.Data))+" → "+compressor.FormatByteSize(len(item.output))).Style(caption, s.FontFeatures("tnum"))
						ui.Button(func() string {
							if copied.Get() == item {
								return "已复制"
							}
							return "复制"
						}).Label("复制 " + item.Name).Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { copyRow(item) })
					})
				})
			})
		})
		ui.Divider().Style(theme.DividerStyle)
		ui.Show(confirm, func() {
			ui.Row().Style(bar, s.Background(theme.BgBannerWarn)).Children(func() {
				ui.Text(func() string {
					return fmt.Sprintf("覆盖原目录下 %d 个同名目标文件？不可撤销。", len(current.Get().existing))
				}).Style(caption, flexible)
				ui.Button("取消").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { confirm.Set(false) })
				ui.Button("确认覆盖").Style(theme.ButtonDangerCompactStyle).OnClick(func() { save(current.Peek().existing, "", true) })
			})
		}, func() {
			ui.Row().Style(bar).Children(func() {
				ui.Text(func() string {
					if busy.Get() {
						return "转换中…"
					}
					if msg := message.Get(); msg != "" {
						return msg
					}
					summary := current.Get()
					if len(summary.rows) == 0 {
						return ""
					}
					if failed := len(summary.rows) - len(summary.valid); failed > 0 {
						return fmt.Sprintf("已转换 %d 张 · 失败 %d 张", len(summary.valid), failed)
					}
					return fmt.Sprintf("已转换 %d 张", len(summary.valid))
				}).Style(caption, flexible)
				ui.Show(func() bool { return !busy.Get() && len(current.Get().valid) > 0 }, func() {
					ui.Show(func() bool { return len(current.Get().existing) > 0 }, func() {
						ui.Button("覆盖同名文件").Style(theme.ButtonDangerCompactStyle).OnClick(func() { confirm.Set(true) })
					})
					ui.Show(func() bool { return len(current.Get().files) == len(current.Get().valid) }, func() {
						ui.Button("保存到原目录").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { save(current.Peek().files, "", false) })
					})
					ui.PrimaryButton("另存为…").Style(theme.ButtonPrimaryCompactStyle).OnClick(saveAs)
				})
			})
		})
	})
}

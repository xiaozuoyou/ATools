package removebg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	panelStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG))
	rowStyle   = s.Of(s.Width(s.Fill), s.Gap(theme.SpaceMD), s.Align(s.Center))
	cardStyle  = s.Of(theme.CardStyle, s.Grow(1), s.Height(s.Fill), s.Width(0), s.Align(s.Center), s.Justify(s.Center), s.Padding(theme.SpaceLG), s.Gap(theme.SpaceMD))
	labelStyle = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.SingleLine(true))
)

func (tool *Feature) RenderView(host feature.ViewHost) {
	ctx := ui.Current()
	runner := async.NewRunner(nil)
	result := ui.NewSignal[*preview](nil)
	status := ui.NewSignal("")
	busy := ui.NewSignal(false)
	var cancel func()
	clear := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		status.Set("")
	}
	ui.OnCleanup(func() {
		runner.Close()
		if cancel != nil {
			cancel()
		}
	})
	start := func(photo feature.ImageAttachment) {
		if runner.Closed() || busy.Peek() {
			return
		}
		clear()
		busy.Set(true)
		result.Set(nil)
		type cutoutResult struct {
			output *preview
			err    error
		}
		async.Run(runner, func(context.Context) cutoutResult {
			output, err := tool.prepare(photo)
			return cutoutResult{output: output, err: err}
		}, ctx.Post, func(res cutoutResult) {
			busy.Set(false)
			if res.err != nil {
				status.Set(res.err.Error())
				return
			}
			result.Set(res.output)
		})
	}
	drop := func(paths []string) {
		if busy.Peek() {
			return
		}
		if len(paths) != 1 {
			clear()
			status.Set("请一次选择一张图片")
			return
		}
		start(feature.ImageAttachment{SourcePath: paths[0]})
	}
	pick := func() {
		tool.options.PickFile(func(paths []string, err error) {
			if runner.Closed() {
				return
			}
			if err != nil {
				clear()
				status.Set("选择图片失败")
				return
			}
			if len(paths) > 0 {
				drop(paths)
			}
		})
	}
	paste := func() {
		if busy.Peek() {
			return
		}
		data := ctx.Clipboard().Data(transfer.FileList, transfer.PNG)
		if paths, err := data.Files(); err == nil && len(paths) > 0 {
			drop(paths)
			return
		}
		if raw, err := data.Read(transfer.PNG); err == nil && len(raw) > 0 {
			start(feature.ImageAttachment{Data: raw})
			return
		}
		clear()
		status.Set("剪贴板中没有图片")
	}
	if host.SetPasteHandler != nil {
		host.SetPasteHandler(paste)
		ui.OnCleanup(func() { host.SetPasteHandler(nil) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyV, paste)
	if photos := host.InitialInput.Attachments(); len(photos) == 1 {
		start(photos[0])
	}

	ui.Column().Style(panelStyle).OnFileDrop(drop).Children(func() {
		ui.Row().Style(s.Of(rowStyle, s.Grow(1), s.Height(0))).Children(func() {
			ui.DynamicOn(result.Get, func(output *preview) {
				if output == nil {
					ui.Column().Style(cardStyle).Children(func() {
						ui.Text(func() string {
							if busy.Get() {
								return "正在去除背景…"
							}
							return "拖入一张 PNG 或 JPEG 图片"
						}).Style(labelStyle)
					})
					return
				}
				showPhoto("原图", output.before)
				showPhoto("透明 PNG", output.after)
			})
		})
		ui.Row().Style(rowStyle).Children(func() {
			ui.Button("选择图片…").Style(theme.ButtonSecondaryActionStyle).Disabled(func() bool { return busy.Get() || tool.options.PickFile == nil }).OnClick(pick)
			ui.Button("粘贴").Style(theme.ButtonSecondaryActionStyle).Disabled(busy.Get).OnClick(paste)
			ui.Text(status).Style(s.Of(labelStyle, s.Grow(1), s.MinWidth(0)))
			ui.DynamicOn(result.Get, func(output *preview) {
				if output == nil {
					return
				}
				if tool.options.CopyImage != nil {
					ui.Button("复制").Style(theme.ButtonSecondaryActionStyle).OnClick(func() {
						clear()
						if tool.options.CopyImage(output.png) != nil {
							status.Set("复制失败")
							return
						}
						status.Set("已复制")
						cancel = ctx.After(1500*time.Millisecond, func() { status.Set("") })
					})
				}
				if tool.options.SaveFile != nil {
					ui.Button("另存为…").Style(theme.ButtonSecondaryActionStyle).OnClick(func() {
						clear()
						tool.options.SaveFile(output.name, output.png, func(path string, err error) {
							if runner.Closed() || result.Peek() != output {
								return
							}
							if err != nil {
								status.Set("保存失败")
							} else if path != "" {
								status.Set("已保存")
							}
						})
					})
				}
				if output.dir != "" {
					ui.PrimaryButton("保存副本").Style(theme.ButtonPrimaryActionStyle).OnClick(func() {
						clear()
						err := saveCopy(filepath.Join(output.dir, output.name), output.png)
						switch {
						case errors.Is(err, os.ErrExist):
							status.Set("副本已存在，请另存为")
						case err != nil:
							status.Set("保存失败")
						default:
							status.Set("已保存到原目录")
						}
					})
				}
			})
		})
	})
}

func showPhoto(label string, bitmap *ui.Bitmap) {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Image(bitmap).Fit(ui.Contain).Style(s.Of(s.Width(s.Fill), s.Height(0), s.Grow(1)))
		ui.Text(label).Style(labelStyle)
	})
}

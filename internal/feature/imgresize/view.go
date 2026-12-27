package imgresizefeature

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	compress "atools/internal/feature/imgcompress"
	"atools/internal/theme"
)

var (
	rowStyle    = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))
	labelStyle  = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.FontFeatures("tnum"))
	flexible    = s.Of(labelStyle, s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	numberStyle = s.Of(s.Width(theme.TileWidth), s.FontSize(theme.FontSizeControl), s.FontFeatures("tnum"), s.TextColor(theme.TextPrimary))
)

type panel struct {
	ctx                            *ui.Context
	opts                           compress.Options
	items                          *ui.Signal[[]*picture]
	spec                           *ui.Signal[sizing]
	width, height, percent, status *ui.Signal[string]
	locked, confirm, busy          *ui.Signal[bool]
	closed                         bool
	cancelTimer                    func()
}

func (tool *Feature) RenderView(host feature.ViewHost) {
	view := &panel{
		ctx: ui.Current(), opts: tool.options,
		items: ui.NewSignalFunc([]*picture(nil), slices.Equal[[]*picture]),
		spec:  ui.NewSignal(sizing{percent: 100}),
		width: ui.NewSignal(""), height: ui.NewSignal(""), percent: ui.NewSignal("100"),
		status: ui.NewSignal(""), locked: ui.NewSignal(true),
		confirm: ui.NewSignal(false), busy: ui.NewSignal(false),
	}
	ui.OnCleanup(func() {
		view.closed = true
		if view.cancelTimer != nil {
			view.cancelTimer()
		}
	})
	view.add(host.InitialInput.Attachments())
	ui.Shortcut(ui.Cmd, ui.KeyV, view.paste)
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG))).OnFileDrop(view.paths).Children(func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Text(func() string {
				if count := len(view.items.Get()); count > 0 {
					return fmt.Sprintf("%d 张图片", count)
				}
				return "拖入 PNG / JPEG / GIF"
			}).Style(flexible)
			ui.Button("选择图片").Style(theme.ButtonSecondaryCompactStyle).Disabled(view.busy).OnClick(view.choose)
			ui.Button("粘贴图片").Style(theme.ButtonSecondaryCompactStyle).Disabled(view.busy).OnClick(view.paste)
			ui.Button("清空").Style(theme.ButtonSecondaryCompactStyle).Disabled(view.busy).OnClick(func() { view.items.Set(nil); view.width.Set(""); view.height.Set(""); view.reset(100) })
		})
		view.controls()
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Overflow(s.Scroll))).Children(func() {
			ui.For(view.items, func(pic *picture) *picture { return pic }, view.item)
		})
		ui.Divider().Style(theme.DividerStyle)
		ui.Row().Style(rowStyle).Children(view.footer)
	})
}

func (view *panel) choose() {
	if view.opts.PickFiles == nil {
		return
	}
	view.opts.PickFiles(func(paths []string, err error) {
		if view.closed {
			return
		}
		if err != nil {
			view.status.Set("选择图片失败")
		} else if len(paths) > 0 {
			view.paths(paths)
		}
	})
}

func (view *panel) paste() {
	data := view.ctx.Clipboard().Data(transfer.FileList, transfer.PNG)
	if paths, err := data.Files(); err == nil && len(paths) > 0 {
		view.paths(paths)
		return
	}
	if raw, err := data.Read(transfer.PNG); err == nil && len(raw) > 0 {
		view.add([]feature.ImageAttachment{{Data: raw}})
		return
	}
	view.status.Set("剪贴板中没有图片")
}

func (view *panel) paths(paths []string) {
	var atts []feature.ImageAttachment
	for _, path := range paths {
		if compress.IsSupportedImagePath(path) {
			atts = append(atts, feature.ImageAttachment{Name: filepath.Base(path), SourcePath: path})
		}
	}
	if len(atts) == 0 {
		view.status.Set("请选择 PNG、JPEG 或 GIF")
		return
	}
	view.add(atts)
}

func (view *panel) add(atts []feature.ImageAttachment) {
	if len(atts) == 0 || view.busy.Peek() {
		return
	}
	view.busy.Set(true)
	view.confirm.Set(false)
	view.status.Set("正在读取…")
	go func() {
		var added []*picture
		for _, att := range atts {
			if att.SourcePath != "" && len(att.Data) == 0 {
				raw, err := os.ReadFile(att.SourcePath)
				if err != nil {
					continue
				}
				att.Data = raw
			}
			pic, err := inspect(att)
			if err == nil {
				added = append(added, &pic)
			}
		}
		view.ctx.Post(func() {
			if view.closed {
				return
			}
			view.busy.Set(false)
			view.status.Set("")
			items := view.items.Peek()
			view.items.Set(append(slices.Clone(items), added...))
			if len(items) == 0 && len(added) > 0 {
				view.reset(100)
			}
			if failed := len(atts) - len(added); failed > 0 {
				view.status.Set(fmt.Sprintf("%d 张无法读取或尺寸过大", failed))
			}
		})
	}()
}

func (view *panel) reset(percent int) {
	view.percent.Set(strconv.Itoa(percent))
	view.locked.Set(true)
	view.edit(view.percent)
}

func (view *panel) edit(field *ui.Signal[string]) {
	view.confirm.Set(false)
	view.status.Set("")
	number := func(input *ui.Signal[string]) int {
		value, err := strconv.Atoi(input.Peek())
		if err != nil || value <= 0 || value > 32768 {
			return 0
		}
		return value
	}
	var spec sizing
	if field == view.percent {
		spec.percent = number(field)
		view.locked.Set(true)
	} else {
		view.percent.Set("")
		if !view.locked.Peek() {
			spec.width = number(view.width)
			spec.height = number(view.height)
			if spec.width == 0 || spec.height == 0 {
				spec = sizing{}
			}
		} else if field == view.height {
			spec.height = number(field)
		} else {
			spec.width = number(field)
		}
	}
	view.spec.Set(spec)
	if items := view.items.Peek(); len(items) > 0 && view.locked.Peek() {
		dst := spec.target(items[0].size)
		if field != view.width {
			view.width.Set(strconv.Itoa(dst.X))
		}
		if field != view.height {
			view.height.Set(strconv.Itoa(dst.Y))
		}
	}
}

func (view *panel) controls() {
	disabled := func() bool { return view.busy.Get() || len(view.items.Get()) == 0 }
	ui.Column().Style(theme.CardStyle).Children(func() {
		ui.Row().Style(rowStyle).Children(func() {
			input := func(label string, field *ui.Signal[string]) {
				ui.Text(label).Style(labelStyle)
				ui.TextInput(field).Label(label + "输入").Style(numberStyle).Disabled(disabled).OnChange(func() { view.edit(field) })
			}
			input("宽", view.width)
			input("高", view.height)
			ui.Text("px").Style(labelStyle)
			ui.Checkbox(view.locked, "锁定比例").Disabled(disabled).OnChange(func() { view.edit(view.width) })
			input("缩放", view.percent)
			ui.Text("%").Style(labelStyle)
		})
		ui.Row().Style(rowStyle).Children(func() {
			for _, percent := range []int{25, 50, 75, 100, 200} {
				ui.Button(fmt.Sprintf("%d%%", percent)).Style(theme.ButtonSecondaryCompactStyle).Disabled(disabled).OnClick(func() { view.reset(percent) })
			}
			for _, width := range []int{1080, 1920} {
				ui.Button(fmt.Sprintf("宽 %d", width)).Style(theme.ButtonSecondaryCompactStyle).Disabled(disabled).OnClick(func() { view.width.Set(strconv.Itoa(width)); view.locked.Set(true); view.edit(view.width) })
			}
		})
	})
}

func (view *panel) item(pic *picture) {
	ui.Row().Style(rowStyle, s.Padding(theme.SpaceSM, 0)).Children(func() {
		name := pic.Name
		if pic.firstFrame {
			name += " · 仅首帧"
		}
		ui.Text(name).Style(flexible, s.TextColor(theme.TextPrimary))
		ui.Text(func() string {
			dst := view.spec.Get().target(pic.size)
			if dst == (image.Point{}) {
				return "尺寸无效或过大"
			}
			estimate := int(float64(len(pic.Data)) * float64(dst.X*dst.Y) / float64(pic.size.X*pic.size.Y))
			return fmt.Sprintf("%d×%d → %d×%d · 约 %s", pic.size.X, pic.size.Y, dst.X, dst.Y, compress.FormatByteSize(max(1, estimate)))
		}).Style(labelStyle)
		ui.Button("复制").Label("复制 " + pic.Name).Style(theme.ButtonSecondaryCompactStyle).Disabled(func() bool { return view.busy.Get() || view.spec.Get().target(pic.size) == (image.Point{}) }).OnClick(func() { view.run([]*picture{pic}, "", true) })
	})
}

func (view *panel) footer() {
	ui.Show(view.confirm, func() {
		ui.Text(func() string {
			return fmt.Sprintf("确认覆盖 %d 张原图？无法撤销。", len(view.items.Get()))
		}).Style(flexible, s.TextColor(theme.DangerText))
		ui.Button("取消").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { view.confirm.Set(false) })
		ui.Button("确认覆盖").Style(theme.ButtonDangerCompactStyle).OnClick(func() { view.run(view.items.Peek(), "", false) })
	}, func() {
		ui.Text(view.status).Style(flexible)
		disabled := func() bool {
			items := view.items.Get()
			spec := view.spec.Get()
			return view.busy.Get() || len(items) == 0 || slices.ContainsFunc(items, func(pic *picture) bool { return spec.target(pic.size) == (image.Point{}) })
		}
		ui.Button("覆盖原图").Style(theme.ButtonDangerCompactStyle).Disabled(func() bool {
			return disabled() || slices.ContainsFunc(view.items.Get(), func(pic *picture) bool { return !pic.canReplace() })
		}).OnClick(func() { view.confirm.Set(true) })
		ui.PrimaryButton("另存到…").Style(theme.ButtonPrimaryActionStyle).Disabled(disabled).OnClick(func() {
			if view.opts.PickDirectory == nil {
				return
			}
			view.opts.PickDirectory(func(dir string, err error) {
				if view.closed {
					return
				}
				if err != nil {
					view.status.Set("选择目录失败")
				} else if dir != "" {
					view.run(view.items.Peek(), dir, false)
				}
			})
		})
	})
}

func (view *panel) run(items []*picture, dir string, copyOnly bool) {
	view.confirm.Set(false)
	view.busy.Set(true)
	view.status.Set("处理中…")
	spec := view.spec.Peek()
	go func() {
		var data []byte
		var err error
		count := 0
		updated := slices.Clone(items)
		for _, pic := range items {
			data, err = pic.render(spec.target(pic.size), copyOnly)
			if err != nil || copyOnly {
				break
			}
			if err = pic.save(dir, data); err != nil {
				break
			}
			if dir == "" {
				saved := *pic
				saved.Data = data
				saved.size = spec.target(pic.size)
				updated[count] = &saved
			}
			count++
		}
		view.ctx.Post(func() {
			if view.closed {
				return
			}
			view.busy.Set(false)
			if count > 0 && dir == "" {
				view.items.Set(updated)
				view.reset(100)
			}
			if err != nil {
				view.status.Set(fmt.Sprintf("完成 %d 张 · %s", count, err))
				return
			}
			if copyOnly {
				if view.opts.CopyImage == nil || view.opts.CopyImage(data) != nil {
					view.status.Set("复制失败")
					return
				}
				view.status.Set("已复制")
				if view.cancelTimer != nil {
					view.cancelTimer()
				}
				view.cancelTimer = view.ctx.After(1500*time.Millisecond, func() {
					if view.status.Peek() == "已复制" {
						view.status.Set("")
					}
				})
			} else if dir == "" {
				view.status.Set(fmt.Sprintf("已覆盖 %d 张", count))
			} else {
				view.status.Set(fmt.Sprintf("已保存 %d 张", count))
			}
		})
	}()
}

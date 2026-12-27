package cropfeature

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	rowStyle = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceMD))
	caption  = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.FontFeatures("tnum"), s.SingleLine(true))
	grow     = s.Of(s.Grow(1), s.MinWidth(0))
)

func (plugin *Feature) RenderView(host feature.ViewHost) {
	ctx := ui.Current()
	current := ui.NewSignal[*source](nil)
	status := ui.NewSignal("")
	closed := false
	ui.OnCleanup(func() { closed = true })
	load := func(att feature.ImageAttachment) {
		src, err := decode(att)
		if err != nil {
			status.Set(err.Error())
			return
		}
		current.Set(src)
		status.Set("")
	}
	if images := host.InitialInput.Attachments(); len(images) > 0 {
		load(images[0])
	}
	open := func(paths []string) {
		if len(paths) != 1 {
			status.Set("一次请选择一张图片")
			return
		}
		path := paths[0]
		data, err := os.ReadFile(path)
		if err != nil {
			status.Set("无法读取图片")
			return
		}
		load(feature.ImageAttachment{Data: data, Name: filepath.Base(path), SourcePath: path})
	}
	paste := func() {
		data := ctx.Clipboard().Data(transfer.FileList, transfer.PNG)
		if paths, err := data.Files(); err == nil && len(paths) > 0 {
			open(paths)
			return
		}
		raw, err := data.Read(transfer.PNG)
		if err != nil || len(raw) == 0 {
			status.Set("剪贴板中没有图片")
			return
		}
		load(feature.ImageAttachment{Data: raw})
	}
	pick := func() {
		plugin.opts.PickFiles(func(paths []string, err error) {
			if closed {
				return
			}
			if err != nil {
				status.Set("选择图片失败")
				return
			}
			if len(paths) > 0 {
				open(paths)
			}
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG)).OnFileDrop(open).Children(func() {
		ui.Row().Style(rowStyle).Children(func() {
			ui.Text(func() string {
				if msg := status.Get(); msg != "" {
					return msg
				}
				if src := current.Get(); src != nil {
					return fmt.Sprintf("原图 %d × %d", src.Bounds().Dx(), src.Bounds().Dy())
				}
				return "PNG / JPEG"
			}).Style(caption, grow)
			ui.Button("粘贴图片").Label("粘贴图片").Style(theme.ButtonSecondaryCompactStyle).OnClick(paste)
			if plugin.opts.PickFiles != nil {
				ui.Button("选择图片").Label("选择图片").Style(theme.ButtonSecondaryCompactStyle).OnClick(pick)
			}
		})
		ui.DynamicOn(current.Get, func(src *source) {
			if src == nil {
				ui.Column().Style(theme.CardStyle, grow, s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text("拖入图片开始剪裁").Style(caption) })
				return
			}
			plugin.editor(src, status)
		})
	})
}

func (plugin *Feature) editor(src *source, status *ui.Signal[string]) {
	ctx := ui.Current()
	bounds := src.Bounds()
	fields := []*ui.Signal[string]{ui.NewSignal("0"), ui.NewSignal("0"), ui.NewSignal(strconv.Itoa(bounds.Dx())), ui.NewSignal(strconv.Itoa(bounds.Dy()))}
	setArea := func(rect image.Rectangle) {
		for index, value := range []int{rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy()} {
			fields[index].Set(strconv.Itoa(value))
		}
	}
	area := ui.NewMemo(func() image.Rectangle {
		var values [4]int
		for index, field := range fields {
			value, err := strconv.ParseUint(field.Get(), 10, 30)
			if err != nil {
				return image.Rectangle{}
			}
			values[index] = int(value)
		}
		return image.Rect(values[0], values[1], values[0]+values[2], values[1]+values[3]).Intersect(bounds)
	})
	invalid := func() bool { return area.Get().Empty() }
	confirm := ui.NewSignal(false)
	copied := ui.NewSignal(false)
	var cancel func()
	closed := false
	ui.OnCleanup(func() {
		closed = true
		if cancel != nil {
			cancel()
		}
	})
	ui.Watch(area.Get, func(next, prev image.Rectangle) {
		if next != prev {
			confirm.Set(false)
			copied.Set(false)
			status.Set("")
		}
	})
	export := func(copyOnly bool) {
		data, err := src.encode(area.Peek(), "png")
		if err != nil {
			status.Set("剪裁失败")
			return
		}
		if copyOnly {
			if err := plugin.opts.CopyImage(data); err != nil {
				status.Set("复制失败")
				return
			}
			if cancel != nil {
				cancel()
			}
			copied.Set(true)
			cancel = ctx.After(1500*time.Millisecond, func() { copied.Set(false) })
			return
		}
		plugin.opts.SaveFile(src.name, data, func(path string, err error) {
			if closed {
				return
			}
			if err != nil {
				status.Set("保存失败")
			} else if path != "" {
				status.Set("已保存")
			}
		})
	}
	ui.Column().Style(theme.CardStyle, grow, s.Height(0), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.DynamicOn(area.Get, func(rect image.Rectangle) {
			if rect.Empty() {
				ui.Text("请输入有效坐标和宽高").Style(caption)
				return
			}
			ui.Image(ui.NewBitmap(src.preview(rect))).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
	})
	ui.Row().Style(rowStyle).Children(func() {
		for index, label := range []string{"X", "Y", "宽", "高"} {
			ui.Text(label).Style(caption)
			ui.TextInput(fields[index]).Label("剪裁"+label).Style(grow, s.Width(0), s.FontSize(theme.FontSizeControl), s.FontFeatures("tnum"))
		}
	})
	ui.Row().Style(rowStyle).Children(func() {
		for _, preset := range []struct {
			label string
			ratio image.Point
		}{{"自由", image.Point{}}, {"1:1", image.Pt(1, 1)}, {"4:3", image.Pt(4, 3)}, {"16:9", image.Pt(16, 9)}} {
			rect := bounds
			if preset.ratio.X > 0 {
				rect = centered(bounds, preset.ratio.X, preset.ratio.Y)
			}
			if !rect.Empty() {
				ui.Button(preset.label).Label(preset.label).Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { setArea(rect) })
			}
		}
		ui.Text(func() string { rect := area.Get(); return fmt.Sprintf("输出 %d × %d", rect.Dx(), rect.Dy()) }).Style(caption, grow, s.TextAlign(s.End))
	})
	ui.Row().Style(rowStyle, s.Justify(s.End)).Children(func() {
		ui.Show(confirm, func() {
			ui.Text("覆盖原图后无法撤销").Style(caption, grow, s.TextColor(theme.DangerText))
			ui.Button("取消").Label("取消").Style(theme.ButtonSecondaryCompactStyle).OnClick(func() { confirm.Set(false) })
			ui.Button("确认覆盖").Label("确认覆盖").Style(theme.ButtonDangerCompactStyle).Disabled(invalid).OnClick(func() {
				confirm.Set(false)
				if err := src.overwrite(area.Peek()); err != nil {
					status.Set("覆盖失败")
					return
				}
				status.Set("已覆盖原图")
			})
		}, func() {
			if src.path != "" {
				ui.Button("覆盖原图").Label("覆盖原图").Style(theme.ButtonDangerCompactStyle).Disabled(invalid).OnClick(func() { confirm.Set(true) })
			}
			if plugin.opts.SaveFile != nil {
				ui.Button("另存为").Label("另存为").Style(theme.ButtonSecondaryActionStyle).Disabled(invalid).OnClick(func() { export(false) })
			}
			if plugin.opts.CopyImage != nil {
				ui.PrimaryButton(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制图片"
				}).Label("复制图片").Style(theme.ButtonPrimaryActionStyle).Disabled(invalid).OnClick(func() { export(true) })
			}
		})
	})
}

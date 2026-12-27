package imgresizefeature

import (
	"context"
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

	"atools/internal/async"
	"atools/internal/feature"
	compress "atools/internal/feature/imgcompress"
	"atools/internal/theme"
)

const (
	modeFixed = iota
	modePercent
)

var (
	panelStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceLG, theme.SpaceMD), s.Gap(theme.SpaceMD))
	bodyStyle  = s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Gap(theme.SpaceLG))
	leftStyle  = s.Of(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(theme.SpaceMD))

	barStyle     = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceMD), s.NoShrink(true))
	flexStyle    = s.Of(s.Grow(1), s.Width(0), s.MinWidth(0))
	vSpacerStyle = s.Of(s.Grow(1))
	summaryStyle = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.FontFeatures("tnum"), s.SingleLine(true))
	labelStyle   = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextSecondary), s.NoShrink(true))
	numberInput  = s.Of(s.Width(theme.SizeInputWidth), s.FontSize(theme.FontSizeControl), s.FontFeatures("tnum"), s.TextColor(theme.TextPrimary))

	scrollStyle = s.Of(s.Width(s.Fill), s.Grow(1), s.Height(0), s.Overflow(s.Scroll))
	gridStyle   = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill), s.Gap(theme.SpaceSM), s.NoShrink(true))

	cardStyle = s.Of(
		theme.CardStyle,
		s.Width(theme.ResizeCardWidth),
		s.NoShrink(true),
		s.Align(s.Stretch),
		s.Padding(theme.SpaceXS, theme.SpaceSM),
		s.Gap(theme.SpaceSM),
	)
	cardThumbStyle = s.Of(
		s.Width(s.Fill),
		s.Height(theme.ResizeThumbSize),
		s.Radius(theme.RadiusSM),
		s.Overflow(s.Clip),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(theme.BgResultField),
	)
	cardThumbImage = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	cardNameRow    = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceXS))
	cardNameStyle  = s.Of(s.FontSize(theme.FontSizeMeta), s.TextColor(theme.TextPrimary), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
	cardCopyBtn    = s.Of(theme.ButtonSecondaryCompactStyle, s.Padding(0, theme.SpaceSM), s.MinWidth(0))

	badgeRowStyle  = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.Space2XS))
	badgeBase      = s.Of(s.Padding(theme.Space2XS), s.Radius(theme.RadiusSM), s.NoShrink(true))
	badgeTextBase  = s.Of(s.FontSize(theme.FontSizeMicro), s.FontFeatures("tnum"), s.SingleLine(true))
	origBadgeStyle = s.Of(badgeBase, s.Background(theme.BgSurfaceSubtle))
	origBadgeText  = s.Of(badgeTextBase, s.TextColor(theme.TextSecondary))
	dstBadgeStyle  = s.Of(badgeBase, s.Background(theme.Accent))
	dstBadgeText   = s.Of(badgeTextBase, s.TextColor(theme.TextOnAccent))
	badgeArrow     = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.NoShrink(true))
	badgeInvalid   = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.DangerText))

	sidebarStyle = s.Of(theme.CardFormStyle, s.Width(theme.ResizeSidebarWidth), s.Height(s.Fill), s.NoShrink(true))
	sidebarTitle = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary))
	sideRow      = s.Of(s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.SpaceSM), s.NoShrink(true))
	radioGroup   = s.Of(s.Width(s.Fill), s.Gap(theme.SpaceSM), s.NoShrink(true))

	emptyCardStyle = s.Of(theme.CardStyle, s.Grow(1), s.Height(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(theme.SpaceMD))
	emptyTitle     = s.Of(s.FontSize(theme.FontSizeBody), s.FontWeight(s.Medium), s.TextColor(theme.TextPrimary))
	emptyHint      = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextMuted))

	sideStatusStyle = s.Of(s.FontSize(theme.FontSizeMicro), s.TextColor(theme.TextMuted), s.Width(s.Fill))
	sideWarnStyle   = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.DangerText), s.Width(s.Fill))
	sideBtnCol      = s.Of(s.Width(s.Fill), s.Gap(theme.SpaceMD), s.NoShrink(true))
	sidePrimaryBtn  = s.Of(theme.ButtonPrimaryActionStyle, s.Width(s.Fill))
	sideDangerBtn   = s.Of(theme.ButtonDangerCompactStyle, s.Width(s.Fill), s.MinWidth(0))
	sideHalfBtn     = s.Of(theme.ButtonSecondaryCompactStyle, s.Grow(1), s.MinWidth(0))
	sideHalfDanger  = s.Of(theme.ButtonDangerCompactStyle, s.Grow(1), s.MinWidth(0))
)

type panel struct {
	ctx                    *ui.Context
	opts                   compress.Options
	pool                   *async.Pool
	runner                 *async.Runner
	items                  *ui.Signal[[]*picture]
	spec                   *ui.Memo[sizing]
	mode                   *ui.Signal[int]
	width, height, percent *ui.Signal[string]
	locked, byHeight       *ui.Signal[bool]
	noUpscale              *ui.Signal[bool]
	confirm, busy          *ui.Signal[bool]
	status                 *ui.Signal[string]
	cancelTimer            func()
}

func (tool *Feature) RenderView(host feature.ViewHost) {
	view := &panel{
		ctx: ui.Current(), opts: tool.options, pool: tool.pool, runner: async.NewRunner(nil),
		items: ui.NewSignalFunc([]*picture(nil), slices.Equal[[]*picture]),
		mode:  ui.NewSignal(modeFixed),
		width: ui.NewSignal(""), height: ui.NewSignal(""), percent: ui.NewSignal("50"),
		locked: ui.NewSignal(true), byHeight: ui.NewSignal(false), noUpscale: ui.NewSignal(false),
		confirm: ui.NewSignal(false), busy: ui.NewSignal(false), status: ui.NewSignal(""),
	}
	view.spec = ui.NewMemo(func() sizing {
		if view.mode.Get() == modePercent {
			return sizing{percent: positiveInt(view.percent.Get())}
		}
		w, h := positiveInt(view.width.Get()), positiveInt(view.height.Get())
		if view.locked.Get() {
			if view.byHeight.Get() {
				return sizing{height: h}
			}
			return sizing{width: w}
		}
		return sizing{width: w, height: h}
	})
	ui.OnCleanup(func() {
		view.runner.Close()
		if view.cancelTimer != nil {
			view.cancelTimer()
		}
	})
	view.add(host.InitialInput.Attachments())
	ui.Shortcut(ui.Cmd, ui.KeyV, view.paste)
	ui.Column().Style(panelStyle).OnFileDrop(view.paths).Children(func() {
		ui.Row().Style(bodyStyle).Children(func() {
			ui.Column().Style(leftStyle).Children(func() {
				view.toolbar()
				ui.Show(view.hasItems, func() {
					ui.Column().Style(scrollStyle).Children(func() {
						ui.Row().Style(gridStyle).Children(func() {
							ui.For(view.items, func(pic *picture) *picture { return pic }, view.card)
						})
					})
				}, func() {
					ui.Column().Style(emptyCardStyle).Children(func() {
						ui.Text("拖入图片到这里").Style(emptyTitle)
						ui.Text("或点击「选择图片」、按 ⌘V 粘贴").Style(emptyHint)
					})
				})
			})
			view.sidebar()
		})
	})
}

func positiveInt(input string) int {
	value, err := strconv.Atoi(input)
	if err != nil || value <= 0 || value > 32768 {
		return 0
	}
	return value
}

func (view *panel) hasItems() bool { return len(view.items.Get()) > 0 }

func (view *panel) target(pic *picture) image.Point {
	return resizeTarget(view.spec.Get(), pic.size, view.noUpscale.Get())
}

func (view *panel) toolbar() {
	ui.Row().Style(barStyle).Children(func() {
		ui.Text(func() string {
			if count := len(view.items.Get()); count > 0 {
				return fmt.Sprintf("%d 张图片", count)
			}
			return "PNG / JPEG / GIF"
		}).Style(summaryStyle, flexStyle)
		ui.Button("选择图片").Style(theme.ButtonSecondaryCompactStyle).Disabled(view.busy).OnClick(view.choose)
		ui.Button("粘贴图片").Style(theme.ButtonSecondaryCompactStyle).Disabled(view.busy).OnClick(view.paste)
		ui.Button("清空").Style(theme.ButtonSecondaryCompactStyle).Disabled(func() bool { return view.busy.Get() || len(view.items.Get()) == 0 }).OnClick(view.clear)
	})
}

func (view *panel) clear() {
	view.items.Set(nil)
	view.width.Set("")
	view.height.Set("")
	view.percent.Set("50")
	view.locked.Set(true)
	view.byHeight.Set(false)
	view.confirm.Set(false)
	view.status.Set("")
}

func (view *panel) choose() {
	if view.opts.PickFiles == nil {
		return
	}
	view.opts.PickFiles(func(paths []string, err error) {
		if view.runner.Closed() {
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
	pool := view.pool
	if pool == nil {
		pool = async.DefaultPool()
	}
	async.Run(view.runner, func(ctx context.Context) []*picture {
		loaded, err := async.Map(pool, ctx, atts, func(_ context.Context, _ int, att feature.ImageAttachment) *picture {
			if att.SourcePath != "" && len(att.Data) == 0 {
				raw, err := os.ReadFile(att.SourcePath)
				if err != nil {
					return nil
				}
				att.Data = raw
			}
			pic, err := inspect(att)
			if err != nil {
				return nil
			}
			return &pic
		})
		if err != nil {
			return nil
		}
		var added []*picture
		for _, pic := range loaded {
			if pic != nil {
				added = append(added, pic)
			}
		}
		return added
	}, view.ctx.Post, func(added []*picture) {
		view.busy.Set(false)
		view.status.Set("")
		items := view.items.Peek()
		view.items.Set(append(slices.Clone(items), added...))
		if len(items) == 0 && len(added) > 0 {
			view.syncFixedTo(added[0].size)
		}
		if failed := len(atts) - len(added); failed > 0 {
			view.status.Set(fmt.Sprintf("%d 张无法读取", failed))
		}
	})
}

func (view *panel) syncFixedTo(src image.Point) {
	view.width.Set(strconv.Itoa(src.X))
	view.height.Set(strconv.Itoa(src.Y))
	view.byHeight.Set(false)
	view.locked.Set(true)
}

func (view *panel) edit(field *ui.Signal[string]) {
	view.confirm.Set(false)
	view.status.Set("")
	if field == view.percent || !view.locked.Peek() {
		return
	}
	items := view.items.Peek()
	if len(items) == 0 {
		return
	}
	src := items[0].size
	if field == view.height {
		view.byHeight.Set(true)
		if h := positiveInt(view.height.Peek()); h > 0 {
			if dst := (sizing{height: h}).target(src); dst != (image.Point{}) {
				view.width.Set(strconv.Itoa(dst.X))
			}
		}
		return
	}
	view.byHeight.Set(false)
	if w := positiveInt(view.width.Peek()); w > 0 {
		if dst := (sizing{width: w}).target(src); dst != (image.Point{}) {
			view.height.Set(strconv.Itoa(dst.Y))
		}
	}
}

func (view *panel) relock() {
	view.confirm.Set(false)
	if !view.locked.Peek() {
		return
	}
	if positiveInt(view.width.Peek()) > 0 {
		view.edit(view.width)
	} else {
		view.edit(view.height)
	}
}

func (view *panel) sidebar() {
	disabled := func() bool { return view.busy.Get() || len(view.items.Get()) == 0 }
	ui.Column().Style(sidebarStyle).Children(func() {
		ui.Text("缩放选项").Style(sidebarTitle)
		ui.Segmented(view.mode, "按像素", "按百分比").FillEqually().Label("缩放模式")
		ui.Show(func() bool { return view.mode.Get() == modeFixed }, func() {
			view.fixedControls(disabled)
		}, func() {
			view.percentControls(disabled)
		})

		ui.Box().Style(vSpacerStyle) // push status and actions to the bottom of the sidebar

		ui.Show(func() bool { return view.status.Get() != "" }, func() {
			ui.Text(view.status).Style(sideStatusStyle)
		})
		ui.Show(view.confirm, func() {
			ui.Text(func() string { return fmt.Sprintf("覆盖 %d 张原图？", len(view.items.Get())) }).Style(sideWarnStyle)
			ui.Row().Style(sideRow).Children(func() {
				ui.Button("取消").Style(sideHalfBtn).OnClick(func() { view.confirm.Set(false) })
				ui.Button("确认覆盖").Style(sideHalfDanger).OnClick(func() { view.run(view.items.Peek(), "", false) })
			})
		}, func() {
			ui.Column().Style(sideBtnCol).Children(func() {
				ui.Button("覆盖原图").Style(sideDangerBtn).Disabled(func() bool {
					return disabled() || slices.ContainsFunc(view.items.Get(), func(pic *picture) bool { return !pic.canReplace() })
				}).OnClick(func() { view.confirm.Set(true) })
				ui.PrimaryButton("另存到…").Style(sidePrimaryBtn).Disabled(func() bool {
					items := view.items.Get()
					return disabled() || slices.ContainsFunc(items, func(pic *picture) bool { return view.target(pic) == (image.Point{}) })
				}).OnClick(view.saveAs)
			})
		})
	})
}

func (view *panel) saveAs() {
	if view.opts.PickDirectory == nil {
		return
	}
	view.opts.PickDirectory(func(dir string, err error) {
		if view.runner.Closed() {
			return
		}
		if err != nil {
			view.status.Set("选择目录失败")
		} else if dir != "" {
			view.run(view.items.Peek(), dir, false)
		}
	})
}

func (view *panel) fixedControls(disabled func() bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.SpaceLG), s.NoShrink(true)).Children(func() {
		inputRow := func(text, a11y string, field *ui.Signal[string]) {
			ui.Row().Style(sideRow).Children(func() {
				ui.Text(text).Style(labelStyle)
				ui.Box().Style(flexStyle)
				ui.TextInput(field).Label(a11y).Style(numberInput).Disabled(disabled).OnChange(func() { view.edit(field) })
			})
		}
		inputRow("宽度 (px)", "宽度输入", view.width)
		inputRow("高度 (px)", "高度输入", view.height)
		ui.Checkbox(view.locked, "保持宽高比").Disabled(disabled).OnChange(view.relock)
		ui.Checkbox(view.noUpscale, "小图不放大").Disabled(disabled)
	})
}

func (view *panel) percentControls(disabled func() bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.SpaceMD), s.NoShrink(true)).Children(func() {
		ui.RadioGroup(func() {
			for _, p := range []int{25, 50, 75, 100} {
				ui.Radio(view.percent, strconv.Itoa(p), fmt.Sprintf("缩放至 %d%%", p))
			}
		}).Label("百分比预设").Style(radioGroup)
		ui.Row().Style(sideRow).Children(func() {
			ui.Text("自定义").Style(labelStyle)
			ui.Box().Style(flexStyle)
			ui.TextInput(view.percent).Label("百分比输入").Style(numberInput).Disabled(disabled).OnChange(func() { view.edit(view.percent) })
			ui.Text("%").Style(labelStyle)
		})
	})
}

func (view *panel) card(pic *picture) {
	ui.Column().Style(cardStyle).Children(func() {
		ui.Box().Style(cardThumbStyle).Children(func() {
			if pic.thumb != nil {
				ui.Image(pic.thumb).Fit(ui.Contain).Style(cardThumbImage)
			}
		})
		ui.Row().Style(cardNameRow).Children(func() {
			ui.Text(pic.Name).Style(cardNameStyle)
			ui.Button("复制").Label("复制 " + pic.Name).Style(cardCopyBtn).Disabled(func() bool {
				return view.busy.Get() || view.target(pic) == (image.Point{})
			}).OnClick(func() { view.run([]*picture{pic}, "", true) })
		})
		ui.Row().Style(badgeRowStyle).Children(func() {
			ui.Box().Style(origBadgeStyle).Children(func() {
				ui.Text(fmt.Sprintf("%d×%d", pic.size.X, pic.size.Y)).Style(origBadgeText)
			})
			ui.Text("→").Style(badgeArrow)
			ui.Show(func() bool { return view.target(pic) != (image.Point{}) }, func() {
				ui.Box().Style(dstBadgeStyle).Children(func() {
					ui.Text(func() string {
						dst := view.target(pic)
						return fmt.Sprintf("%d×%d", dst.X, dst.Y)
					}).Style(dstBadgeText)
				})
			}, func() {
				ui.Text("尺寸过大").Style(badgeInvalid)
			})
		})
	})
}

func (view *panel) run(items []*picture, dir string, copyOnly bool) {
	view.confirm.Set(false)
	view.busy.Set(true)
	view.status.Set("处理中…")
	spec := view.spec.Peek()
	noUpscale := view.noUpscale.Peek()
	targetOf := func(size image.Point) image.Point { return resizeTarget(spec, size, noUpscale) }
	type runResult struct {
		data    []byte
		err     error
		count   int
		updated []*picture
	}
	async.Run(view.runner, func(ctx context.Context) runResult {
		res := runResult{updated: slices.Clone(items)}
		for _, pic := range items {
			if ctx.Err() != nil {
				break
			}
			res.data, res.err = pic.render(targetOf(pic.size), copyOnly)
			if res.err != nil || copyOnly {
				break
			}
			if res.err = pic.save(dir, res.data); res.err != nil {
				break
			}
			if dir == "" {
				saved := *pic
				saved.Data = res.data
				saved.size = targetOf(pic.size)
				if thumb, err := decodeThumb(res.data); err == nil {
					saved.thumb = thumb
				}
				res.updated[res.count] = &saved
			}
			res.count++
		}
		return res
	}, view.ctx.Post, func(res runResult) {
		view.busy.Set(false)
		if res.count > 0 && dir == "" {
			view.items.Set(res.updated)
			view.syncFixedTo(res.updated[0].size)
			view.percent.Set("100")
		}
		if res.err != nil {
			view.status.Set(fmt.Sprintf("完成 %d 张 · %s", res.count, res.err))
			return
		}
		if copyOnly {
			if view.opts.CopyImage == nil || view.opts.CopyImage(res.data) != nil {
				view.status.Set("复制失败")
				return
			}
			view.status.Set("已复制")
			if view.cancelTimer != nil {
				view.cancelTimer()
			}
			view.cancelTimer = view.ctx.After(1500*time.Millisecond, func() {
				if !view.runner.Closed() && view.status.Peek() == "已复制" {
					view.status.Set("")
				}
			})
		} else if dir == "" {
			view.status.Set(fmt.Sprintf("已覆盖 %d 张", res.count))
		} else {
			view.status.Set(fmt.Sprintf("已保存 %d 张", res.count))
		}
	})
}

package calculatorfeature

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
)

var (
	bar     = s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(theme.SpaceSM))
	caption = s.Of(s.FontSize(theme.FontSizeSub), s.TextColor(theme.TextMuted), s.FontFeatures("tnum"))
	answer  = s.Of(s.FontSize(theme.FontSizeTitle), s.FontWeight(s.Semibold), s.TextColor(theme.TextPrimary), s.FontFeatures("tnum"), s.MaxLines(1))
	link    = s.Of(s.Width(s.Fill), s.MaxLines(1), s.FontSize(theme.FontSizeBody), s.TextColor(theme.TextSecondary), s.Hover(s.Background(theme.BgHover)), s.Radius(theme.RadiusSM))
)

type preview struct {
	value   float64
	message string
}

func (f *Feature) RenderView(host feature.ViewHost) {
	ctx := ui.Current()
	query := host.Query
	if query == nil {
		query = ui.NewSignal("")
	}
	rows, readErr := load(f.path)
	sheet := 0
	revision := ui.NewSignal(0)
	confirm := ui.NewSignal(false)
	initialStatus := ""
	if readErr != nil {
		initialStatus = "无法读取历史记录"
	}
	status := ui.NewSignal(initialStatus)
	current := ui.NewMemo(func() preview {
		revision.Get()
		input := strings.TrimSpace(strings.TrimSuffix(query.Get(), "="))
		if input == "" {
			if sheet > 0 {
				return preview{value: rows[0].Value}
			}
			return preview{message: "输入算式开始计算"}
		}
		var last *float64
		if sheet > 0 {
			last = &rows[0].Value
		}
		value, err := calculate(input, last)
		if err != nil {
			return preview{message: err.Error()}
		}
		return preview{value: value}
	})
	refresh := func() { confirm.Set(false); revision.Update(func(n int) int { return n + 1 }) }
	persist := func(next []entry, count int) bool {
		if readErr != nil {
			return false
		}
		if err := save(f.path, next); err != nil {
			status.Set("历史保存失败")
			return false
		}
		rows = next
		sheet = count
		status.Set("")
		refresh()
		return true
	}
	submit := func() {
		input := strings.TrimSpace(strings.TrimSuffix(query.Peek(), "="))
		result := current.Peek()
		if input == "" || result.message != "" {
			query.Set(input)
			return
		}
		next := append([]entry{{input, result.value, time.Now()}}, rows...)
		if persist(next[:min(len(next), limit)], min(sheet+1, limit)) {
			query.Set("")
		}
	}
	if host.Submit != nil {
		seq := host.Submit.Peek()
		ui.Watch(host.Submit.Get, func(n, _ uint64) {
			if n != seq {
				seq = n
				submit()
			}
		})
	}
	ui.Watch(query.Get, func(input, _ string) {
		if strings.HasSuffix(input, "=") {
			submit()
		}
	})
	remove := func(index int) {
		count := sheet
		if index < count {
			count--
		}
		persist(slices.Delete(slices.Clone(rows), index, index+1), count)
	}
	copied := ui.NewSignal(false)
	ui.Watch(current.Get, func(_, _ preview) { copied.Set(false) })
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	copyResult := func() {
		value := strings.ReplaceAll(format(current.Peek().value), ",", "")
		if f.copyText == nil || f.copyText(value) != nil {
			status.Set("复制失败")
			return
		}
		copied.Set(true)
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(1500*time.Millisecond, func() { copied.Set(false) })
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG)).Children(func() {
		ui.Column().Style(theme.CardStyle, s.Width(0), s.Grow(3), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(bar).Children(func() {
				ui.Text("计算稿纸").Style(caption)
				ui.Button("新建稿纸").Style(theme.ButtonSecondaryCompactStyle).KeepFocus().OnClick(func() { sheet = 0; query.Set(""); refresh() })
			})
			ui.Row().Style(bar).Children(func() {
				ui.Text(func() string {
					result := current.Get()
					if result.message != "" {
						return result.message
					}
					return "= " + format(result.value)
				}).Style(answer, s.Width(0), s.Grow(1), s.Dynamic(func() s.Attr {
					if current.Get().message != "" {
						return s.Of(caption, s.MaxLines(2))
					}
					return s.FontSize(theme.FontSizeDisplay)
				}))
				ui.Button(func() string {
					if copied.Get() {
						return "已复制"
					}
					return "复制"
				}).Label("复制结果").Style(theme.ButtonPrimaryCompactStyle).KeepFocus().Disabled(func() bool { return current.Get().message != "" }).OnClick(copyResult)
			})
			ui.Show(func() bool { return status.Get() != "" }, func() { ui.Text(status).Style(caption, s.TextColor(theme.DangerText)) })
			ui.DynamicOn(revision.Get, func(_ int) {
				scrollRows(func() {
					for _, row := range rows[:sheet] {
						ui.Row().Style(bar).Children(func() {
							ui.Text(row.Formula).Style(caption, s.Width(0), s.Grow(1), s.MaxLines(1))
							ui.Text(row.Time.Local().Format("15:04:05")).Style(caption)
						})
						ui.Text("= " + format(row.Value)).Style(answer)
					}
				})
			})
		})
		ui.Column().Style(theme.CardStyle, s.Width(0), s.Grow(2), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(bar).Children(func() {
				ui.Text("历史记录").Style(caption)
				ui.Button(func() string {
					if confirm.Get() {
						return "确认清空"
					}
					return "清空历史"
				}).Style(theme.ButtonDangerCompactStyle).KeepFocus().Disabled(func() bool { revision.Get(); return len(rows) == 0 }).OnClick(func() {
					if confirm.Peek() {
						persist(nil, 0)
					} else {
						confirm.Set(true)
					}
				})
			})
			ui.DynamicOn(revision.Get, func(_ int) {
				scrollRows(func() {
					if len(rows) == 0 {
						ui.Text("暂无记录").Style(caption)
					}
					for index, row := range rows {
						ui.Row().Style(bar).Children(func() {
							ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(theme.SpaceXS)).Children(func() {
								ui.Text(row.Time.Local().Format("01-02 15:04:05")).Style(caption)
								ui.Text(row.Formula).Style(link).Label("复用算式 " + row.Formula).KeepFocus().OnClick(func() { query.Set(row.Formula) })
								ui.Text("= "+format(row.Value)).Style(link, answer).Label("复用结果 " + row.Formula).KeepFocus().OnClick(func() { query.Set(strconv.FormatFloat(row.Value, 'g', -1, 64)) })
							})
							ui.Button("×").Label("删除算式 " + row.Formula).Style(theme.ButtonDangerCompactStyle).KeepFocus().OnClick(func() { remove(index) })
						})
					}
				})
			})
		})
	})
}

func scrollRows(render func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.Overflow(s.Scroll), s.Gap(theme.SpaceMD)).Children(render)
}

package calculatorfeature

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

var (
	calcClearIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<path d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/>` +
			`</svg>`,
	))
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
	initialExpr := ""
	if host.InitialInput != nil && host.InitialInput.Kind == feature.InputText {
		initialExpr = strings.TrimSpace(host.InitialInput.Text)
	}
	query := ui.NewSignal(initialExpr)
	inputFocused := ui.NewSignal(false)
	var exprInput *ui.TextInputElement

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
	lastExpr := initialExpr
	setQuery := func(v string) {
		lastExpr = v
		if exprInput != nil && exprInput.Valid() {
			exprInput.ReplaceText(0, math.MaxInt, v)
			return
		}
		query.Set(v)
	}
	submit := func() {
		input := strings.TrimSpace(strings.TrimSuffix(query.Peek(), "="))
		result := current.Peek()
		if input == "" || result.message != "" {
			setQuery(input)
			return
		}
		next := append([]entry{{input, result.value, time.Now()}}, rows...)
		if persist(next[:min(len(next), limit)], min(sheet+1, limit)) {
			setQuery("")
		}
	}
	ui.Watch(query.Get, func(input, _ string) {
		if input == lastExpr {
			return
		}
		lastExpr = input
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
	copyResult := func() {
		value := strings.ReplaceAll(format(current.Peek().value), ",", "")
		if f.copyText == nil || f.copyText(value) != nil {
			status.Set("复制失败")
			return
		}
		toast.Show(ctx, "已复制")
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.SpaceXL, theme.Space4XL), s.Gap(theme.SpaceLG)).Children(func() {
		ui.Row().
			Label("算式输入栏").
			Style(theme.ToolInputWrapStyle, s.Dynamic(func() s.Attr {
				if inputFocused.Get() {
					return theme.ToolInputFocusedStyle
				}
				return s.Attr{}
			})).
			Children(func() {
				exprInput = ui.TextInput(query).
					Placeholder("输入算式，回车记录 · ans 引用上一条").
					OnSubmit(submit).
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEscape && k.Mods == 0 && query.Peek() != "" {
							setQuery("")
							return true
						}
						return false
					})
				exprInput.
					Label("算式输入框").
					Style(theme.ToolInputFieldStyle, s.FontFeatures("tnum")).
					OnFocus(func(in bool) { inputFocused.Set(in) }).
					FocusRing(false).
					AutoFocus()

				ui.Show(func() bool { return query.Get() != "" }, func() {
					ui.ButtonBase().
						Label("清空算式").
						Tooltip("清空算式").
						KeepFocus().
						FocusRing(false).
						Style(theme.IconButtonMiniStyle).
						OnClick(func() {
							setQuery("")
							if exprInput != nil && exprInput.Valid() {
								exprInput.Focus()
							}
						}).
						Children(func() {
							ui.Icon(calcClearIcon).Style(theme.IconButtonMiniGlyphStyle)
						})
				})
			})

		ui.Row().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.Gap(theme.SpaceLG)).Children(func() {
			ui.Column().Style(theme.CardStyle, s.Width(0), s.Grow(3), s.Height(s.Fill)).Children(func() {
				ui.Row().Style(bar).Children(func() {
					ui.Text("计算稿纸").Style(caption)
					ui.Button("新建稿纸").Style(theme.ButtonSecondaryCompactStyle).KeepFocus().OnClick(func() { sheet = 0; setQuery(""); refresh() })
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
					ui.Button("复制").Label("复制结果").Style(theme.ButtonPrimaryCompactStyle).KeepFocus().Disabled(func() bool { return current.Get().message != "" }).OnClick(copyResult)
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
									ui.Text(row.Formula).Style(link).Label("复用算式 " + row.Formula).KeepFocus().OnClick(func() {
										setQuery(row.Formula)
										if exprInput != nil && exprInput.Valid() {
											exprInput.Focus()
										}
									})
									ui.Text("= "+format(row.Value)).Style(link, answer).Label("复用结果 " + row.Formula).KeepFocus().OnClick(func() {
										setQuery(strconv.FormatFloat(row.Value, 'g', -1, 64))
										if exprInput != nil && exprInput.Valid() {
											exprInput.Focus()
										}
									})
								})
								ui.Button("×").Label("删除算式 " + row.Formula).Style(theme.ButtonDangerCompactStyle).KeepFocus().OnClick(func() { remove(index) })
							})
						}
					})
				})
			})
		})
	})
}

func scrollRows(render func()) {
	ui.Column().Style(s.Width(s.Fill), s.Height(0), s.Grow(1), s.Overflow(s.Scroll), s.Gap(theme.SpaceMD)).Children(render)
}

package timestampfeature

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

var _ feature.CustomViewFeature = (*Feature)(nil)

var (
	tsCardBg     = s.LightDark(s.Hex("#F7F8FA"), s.Hex("#23262D"))
	tsCardBorder = s.LightDark(s.Hex("#E5E8EE"), s.Hex("#343844"))
	tsResultBg   = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1B1E24"))

	tsPanelStyle = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(14, 18),
		s.Gap(10),
		s.Overflow(s.Scroll),
	)
	tsTopBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(10),
		s.Width(s.Fill),
	)
	tsCardStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Gap(8),
		s.Radius(10),
		s.Background(tsCardBg),
		s.BorderWidth(1),
		s.BorderColor(tsCardBorder),
	)
	tsLiveCardStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Width(s.Fill),
		s.Padding(10, 14),
		s.Gap(12),
		s.Radius(10),
		s.Background(tsCardBg),
		s.BorderWidth(1),
		s.BorderColor(tsCardBorder),
	)
	tsCardHeaderStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Width(s.Fill),
	)
	tsRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Width(s.Fill),
	)
	tsLiveColStyle   = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	tsLiveValueStyle = s.Of(s.FontSize(20), s.FontWeight(s.Semibold), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true))
	tsLiveSubStyle   = s.Of(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	tsTitleStyle     = s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
	tsInputGrowStyle = s.Of(s.Grow(1), s.MinWidth(0), s.FontFeatures("tnum"))
	tsResultBoxStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Padding(6, 10),
		s.Radius(6),
		s.Background(tsResultBg),
		s.BorderWidth(1),
		s.BorderColor(tsCardBorder),
	)
	tsResultValueStyle = s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.FontFeatures("tnum"), s.TextColor(s.Palette.Text), s.SingleLine(true))
	tsResultErrorStyle = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	tsActionsStyle     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true))
	tsSelectStyle      = s.Of(s.Width(176))
	tsMiniBtnStyle     = s.Of(s.Height(26), s.Padding(0, 10), s.Radius(6), s.FontSize(12))
	tsActionBtnStyle   = s.Of(s.Height(28), s.MinWidth(64), s.Padding(0, 12), s.Radius(6), s.FontSize(12.5))
)

// RenderView renders the interactive Unix timestamp <-> datetime converter panel.
func (f *Feature) RenderView(host feature.ViewHost) {
	c := ui.Current()
	initialNow := f.now()
	defaultTZKey := "Asia/Shanghai"
	defaultLoc := LoadTimezone(defaultTZKey, f.location())

	unitIdx := ui.NewSignal(int(UnitSeconds))
	tzKey := ui.NewSignal(defaultTZKey)
	liveNow := ui.NewSignalFunc(initialNow, func(a, b time.Time) bool { return a.Equal(b) })
	paused := ui.NewSignal(false)

	tsInput := ui.NewSignal(FormatTimestamp(initialNow, UnitSeconds))
	dateInput := ui.NewSignal(FormatDateTimeForUnit(initialNow, defaultLoc, UnitSeconds))

	copiedTag := ui.NewSignal("") // "", "now", "date", "ts"
	var cancelCopyTimer func()
	var cancelTick func()
	cleaned := false

	scheduleTick := func() {}
	scheduleTick = func() {
		if cleaned {
			return
		}
		cancelTick = c.After(time.Second, func() {
			if cleaned {
				return
			}
			if !paused.Peek() {
				liveNow.Set(f.now())
			}
			scheduleTick()
		})
	}
	scheduleTick()

	ui.OnCleanup(func() {
		cleaned = true
		if cancelTick != nil {
			cancelTick()
		}
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
	})

	copyWithFeedback := func(tag, value string) {
		if value == "" {
			return
		}
		if f.copyText != nil {
			_ = f.copyText(value)
		}
		copiedTag.Set(tag)
		if cancelCopyTimer != nil {
			cancelCopyTimer()
		}
		cancelCopyTimer = c.After(1500*time.Millisecond, func() {
			copiedTag.Set("")
		})
	}

	// Keep tsInput scale aligned when the user switches seconds/ms/ns if tsInput holds a valid value.
	ui.Watch(unitIdx.Get, func(next, prev int) {
		if t, ok := ParseTimestampWithUnit(tsInput.Peek(), Unit(prev)); ok {
			tsInput.Set(FormatTimestamp(t, Unit(next)))
		}
	})

	// Bridge quick inputs pasted in the top launcher bar into the corresponding input box.
	if host.Query != nil {
		ui.Watch(host.Query.Get, func(q, _ string) {
			trimmed := strings.TrimSpace(q)
			if trimmed == "" {
				return
			}
			if _, unitName, ok := parseUnixTimestamp(trimmed); ok {
				switch unitName {
				case "毫秒":
					unitIdx.Set(int(UnitMilliseconds))
				case "纳秒":
					unitIdx.Set(int(UnitNanoseconds))
				default:
					unitIdx.Set(int(UnitSeconds))
				}
				tsInput.Set(trimmed)
				return
			}
			loc := LoadTimezone(tzKey.Peek(), f.location())
			if _, ok := parseDateTime(trimmed, loc); ok {
				dateInput.Set(trimmed)
			}
		})
	}

	liveTimestamp := ui.NewMemo(func() string {
		return FormatTimestamp(liveNow.Get(), Unit(unitIdx.Get()))
	})
	liveDateText := ui.NewMemo(func() string {
		loc := LoadTimezone(tzKey.Get(), f.location())
		return FormatDateTimeForUnit(liveNow.Get(), loc, UnitSeconds) + " · " + TimezoneLabel(tzKey.Get())
	})

	tsToDate := ui.NewMemo(func() string {
		raw := strings.TrimSpace(tsInput.Get())
		if raw == "" {
			return ""
		}
		u := Unit(unitIdx.Get())
		t, ok := ParseTimestampWithUnit(raw, u)
		if !ok {
			return ""
		}
		loc := LoadTimezone(tzKey.Get(), f.location())
		return FormatDateTimeForUnit(t, loc, u)
	})

	dateToTs := ui.NewMemo(func() string {
		raw := strings.TrimSpace(dateInput.Get())
		if raw == "" {
			return ""
		}
		loc := LoadTimezone(tzKey.Get(), f.location())
		t, ok := parseDateTime(raw, loc)
		if !ok {
			return ""
		}
		return FormatTimestamp(t, Unit(unitIdx.Get()))
	})

	tzKeys := TimezoneKeys()

	ui.Column().Style(tsPanelStyle).Children(func() {
		// Top controls: unit tabs + timezone select
		ui.Row().Style(tsTopBarStyle).Children(func() {
			ui.Segmented(unitIdx, "秒 (s)", "毫秒 (ms)", "纳秒 (ns)").Label("时间单位")
			ui.SelectNamed(tzKey, tzKeys, TimezoneLabel).Label("时区选择").Style(tsSelectStyle)
		})

		// Live current timestamp card
		ui.Row().Style(tsLiveCardStyle).Children(func() {
			ui.Column().Style(tsLiveColStyle).Children(func() {
				ui.Text(liveTimestamp).Label("当前时间戳数值").Style(tsLiveValueStyle)
				ui.Text(liveDateText).Style(tsLiveSubStyle)
			})
			ui.Row().Style(tsActionsStyle).Children(func() {
				ui.Button(func() string {
					if paused.Get() {
						return "继续"
					}
					return "暂停"
				}).Label("暂停或继续").Style(tsActionBtnStyle).OnClick(func() {
					next := !paused.Peek()
					paused.Set(next)
					if !next {
						liveNow.Set(f.now())
					}
				})
				ui.PrimaryButton(func() string {
					if copiedTag.Get() == "now" {
						return "已复制"
					}
					return "复制"
				}).Label("复制当前时间戳").Style(tsActionBtnStyle).OnClick(func() {
					copyWithFeedback("now", liveTimestamp.Peek())
				})
			})
		})

		// Timestamp -> Datetime card
		ui.Column().Style(tsCardStyle).Children(func() {
			ui.Row().Style(tsCardHeaderStyle).Children(func() {
				ui.Text("时间戳 → 日期").Style(tsTitleStyle)
				ui.Button("填入当前").Style(tsMiniBtnStyle).OnClick(func() {
					tsInput.Set(FormatTimestamp(f.now(), Unit(unitIdx.Peek())))
				})
			})
			ui.Row().Style(tsRowStyle).Children(func() {
				ui.TextInput(tsInput).Placeholder("输入 Unix 时间戳…").Label("时间戳输入").Style(tsInputGrowStyle)
				ui.Box().Style(tsResultBoxStyle).Children(func() {
					ui.Text(func() string {
						if v := tsToDate.Get(); v != "" {
							return v
						}
						if strings.TrimSpace(tsInput.Get()) == "" {
							return "—"
						}
						return "格式无效"
					}).Label("时间戳转日期结果").Style(s.Dynamic(func() s.Attr {
						if tsToDate.Get() != "" {
							return tsResultValueStyle
						}
						return tsResultErrorStyle
					}))
				})
				ui.Button(func() string {
					if copiedTag.Get() == "date" {
						return "已复制"
					}
					return "复制"
				}).Label("复制日期结果").Style(tsActionBtnStyle).Disabled(func() bool { return tsToDate.Get() == "" }).OnClick(func() {
					copyWithFeedback("date", tsToDate.Peek())
				})
			})
		})

		// Datetime -> Timestamp card
		ui.Column().Style(tsCardStyle).Children(func() {
			ui.Row().Style(tsCardHeaderStyle).Children(func() {
				ui.Text("日期 → 时间戳").Style(tsTitleStyle)
				ui.Button("设为现在").Style(tsMiniBtnStyle).OnClick(func() {
					loc := LoadTimezone(tzKey.Peek(), f.location())
					dateInput.Set(FormatDateTimeForUnit(f.now(), loc, Unit(unitIdx.Peek())))
				})
			})
			ui.Row().Style(tsRowStyle).Children(func() {
				ui.TextInput(dateInput).Placeholder("YYYY-MM-DD HH:MM:SS").Label("日期输入").Style(tsInputGrowStyle)
				ui.Box().Style(tsResultBoxStyle).Children(func() {
					ui.Text(func() string {
						if v := dateToTs.Get(); v != "" {
							return v
						}
						if strings.TrimSpace(dateInput.Get()) == "" {
							return "—"
						}
						return "格式无效"
					}).Label("日期转时间戳结果").Style(s.Dynamic(func() s.Attr {
						if dateToTs.Get() != "" {
							return tsResultValueStyle
						}
						return tsResultErrorStyle
					}))
				})
				ui.Button(func() string {
					if copiedTag.Get() == "ts" {
						return "已复制"
					}
					return "复制"
				}).Label("复制时间戳结果").Style(tsActionBtnStyle).Disabled(func() bool { return dateToTs.Get() == "" }).OnClick(func() {
					copyWithFeedback("ts", dateToTs.Peek())
				})
			})
		})
	})
}

package timestampfeature

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func TestTimestampFeatureConversionsAndRootInstantMatch(t *testing.T) {
	tz := time.FixedZone("CST", 8*3600)
	fixed := time.Date(2026, 12, 27, 8, 30, 0, 0, tz)

	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	f.now = func() time.Time { return fixed }
	f.loc = tz

	// Empty scoped query shows current time rows.
	nowRes := f.MatchScoped("")
	if len(nowRes) < 3 || nowRes[0].Title != "2026-12-27 08:30:00" {
		t.Fatalf("empty scoped = %+v", nowRes)
	}

	// Unix seconds timestamp in root search yields instant local time result.
	rootRes := f.Match("1798331400")
	if len(rootRes) != 1 || rootRes[0].Title != "2026-12-27 08:30:00" {
		t.Fatalf("root instant match = %+v", rootRes)
	}
	if err := rootRes[0].Execute(); err != nil {
		t.Fatal(err)
	}
	if len(copied) != 1 || copied[0] != "2026-12-27 08:30:00" {
		t.Fatalf("copied = %v", copied)
	}

	// Millisecond timestamp in scoped search.
	msRes := f.MatchScoped("1798331400000")
	if len(msRes) < 2 || msRes[0].Title != "2026-12-27 08:30:00" || msRes[1].Title != "1798331400" {
		t.Fatalf("ms scoped = %+v", msRes)
	}

	// Datetime string to Unix timestamp.
	dtRes := f.MatchScoped("2026-12-27 08:30:00")
	if len(dtRes) < 2 || dtRes[1].Title != "1798331400" {
		t.Fatalf("datetime scoped = %+v", dtRes)
	}

	// Invalid string yields no results.
	if bad := f.MatchScoped("not-a-time"); len(bad) != 0 {
		t.Fatalf("invalid scoped = %+v, want empty", bad)
	}
}

func TestTimestampUnitAndTimezoneHelpers(t *testing.T) {
	shanghai := LoadTimezone("Asia/Shanghai", time.UTC)
	ts, ok := ParseTimestampWithUnit("1798331400123", UnitMilliseconds)
	if !ok {
		t.Fatal("failed to parse millisecond timestamp")
	}
	if got := FormatDateTimeForUnit(ts, shanghai, UnitMilliseconds); got != "2026-12-27 08:30:00.123" {
		t.Fatalf("ms date = %q, want 2026-12-27 08:30:00.123", got)
	}
	if got := FormatDateTimeForUnit(ts, time.UTC, UnitSeconds); got != "2026-12-27 00:30:00" {
		t.Fatalf("utc date = %q, want 2026-12-27 00:30:00", got)
	}
	if got := FormatTimestamp(ts, UnitNanoseconds); got != "1798331400123000000" {
		t.Fatalf("ns timestamp = %q", got)
	}
}

func TestTimestampCustomViewInteractive(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	curTime := time.Date(2026, 12, 27, 8, 30, 0, 0, shanghai)

	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	f.now = func() time.Time { return curTime }
	f.loc = shanghai

	query := ui.NewSignal("")
	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{Query: query})
	}, 680, 380)

	// Initial state shows live Unix seconds and Beijing time.
	if !tt.HasText("1798331400") || !tt.HasText("2026-12-27 08:30:00") {
		t.Fatalf("missing initial timestamp texts: %q", tt.Texts())
	}

	// Advancing clock by 1s updates live timestamp when running.
	curTime = curTime.Add(time.Second)
	tt.Advance(time.Second)
	if !tt.HasText("1798331401") {
		t.Fatalf("expected live timestamp to advance to 1798331401: %q", tt.Texts())
	}

	// Pausing freezes live timestamp even as clock advances.
	if err := tt.Click("暂停或继续"); err != nil {
		t.Fatalf("click pause: %v", err)
	}
	tt.Frame()
	curTime = curTime.Add(5 * time.Second)
	tt.Advance(time.Second)
	if tt.HasText("1798331406") {
		t.Fatalf("paused timestamp should not advance: %q", tt.Texts())
	}

	// Resuming refreshes immediately to latest time.
	if err := tt.Click("暂停或继续"); err != nil {
		t.Fatalf("click resume: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1798331406") {
		t.Fatalf("resumed timestamp should refresh to 1798331406: %q", tt.Texts())
	}

	// Copy current live timestamp.
	if err := tt.Click("复制当前时间戳"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "1798331406" {
		t.Fatalf("copied live ts = %v, want [1798331406]", copied)
	}

	// Switch unit to milliseconds -> live timestamp and conversions update to ms.
	if err := tt.Click("毫秒 (ms)"); err != nil {
		t.Fatalf("click ms tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1798331406000") || !tt.HasText("2026-12-27 08:30:00.000") {
		t.Fatalf("expected millisecond outputs: %q", tt.Texts())
	}

	// Copy converted date result and converted timestamp result.
	if err := tt.Click("复制日期结果"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("复制时间戳结果"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copied) != 3 || copied[1] != "2026-12-27 08:30:00.000" || copied[2] != "1798331400000" {
		t.Fatalf("copied results = %v", copied)
	}

	// Switch timezone to UTC via Select popup and verify 8-hour shift.
	if err := tt.Click("时区选择"); err != nil {
		t.Fatalf("open timezone select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("UTC (UTC+0)"); err != nil {
		t.Fatalf("select UTC: %v", err)
	}
	tt.Frame()
	if !tt.HasText("2026-12-27 00:30:00.000") {
		t.Fatalf("expected UTC converted datetime 2026-12-27 00:30:00.000: %q", tt.Texts())
	}

	// Switch unit to nanoseconds.
	if err := tt.Click("纳秒 (ns)"); err != nil {
		t.Fatalf("click ns tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("1798331406000000000") {
		t.Fatalf("expected nanosecond live timestamp: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestTimestampContextMatcherAndInitialPayload(t *testing.T) {
	shanghai := time.FixedZone("CST", 8*3600)
	f := New(nil)
	f.now = func() time.Time { return time.Date(2026, 12, 27, 8, 30, 0, 0, shanghai) }
	f.loc = shanghai

	// Datetime string suggests "转换为时间戳" with preview.
	dtMatches := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "2026-12-27 10:00:00"})
	if len(dtMatches) != 1 || dtMatches[0].Title != "转换为时间戳" || dtMatches[0].Kind != feature.ResultEnter || dtMatches[0].Payload == nil {
		t.Fatalf("datetime context match = %+v", dtMatches)
	}

	// Slash date format also matches.
	if slashMatches := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "2026/12/27"}); len(slashMatches) != 1 || slashMatches[0].Title != "转换为时间戳" {
		t.Fatalf("slash date match = %+v", slashMatches)
	}

	// 13-digit ms timestamp suggests "转换为时间" and prefills ms unit when passed to RenderView.
	tsMatches := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "1798331400123"})
	if len(tsMatches) != 1 || tsMatches[0].Title != "转换为时间" || tsMatches[0].Payload == nil {
		t.Fatalf("ms timestamp context match = %+v", tsMatches)
	}

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{InitialInput: tsMatches[0].Payload})
	}, 680, 380)
	if !tt.HasText("2026-12-27 08:30:00.123") {
		t.Fatalf("expected prefilled ms conversion result: %q", tt.Texts())
	}
}

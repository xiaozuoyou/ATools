package timestampfeature

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "timestamp"
	accentColor = "#F59E0B"
)

var clockIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>`,
)

// Feature provides Unix timestamp <-> datetime conversion.
type Feature struct {
	copyText func(string) error
	now      func() time.Time
	loc      *time.Location
}

// New creates the timestamp converter feature.
func New(copyText func(string) error) *Feature {
	return &Feature{
		copyText: copyText,
		now:      time.Now,
		loc:      time.Local,
	}
}

// Meta describes the timestamp converter tool.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "时间戳转换",
		Description: "Unix 秒/毫秒时间戳与日期时间双向互转",
		Version:     version.Current,
		Keywords:    []string{"时间戳", "时间戳转换", "时间", "日期", "timestamp", "time", "ts", "unix", "sjc"},
		Placeholder: "输入 Unix 时间戳或日期时间（如 2026-12-27 12:00:00）…",
		IconSVG:     clockIconSVG,
		Color:       accentColor,
	}
}

// Match offers instant conversion in root search when the query looks like a Unix timestamp.
func (f *Feature) Match(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil
	}
	if ts, unit, ok := parseUnixTimestamp(trimmed); ok {
		localStr := ts.In(f.location()).Format("2006-01-02 15:04:05")
		return []feature.Result{
			f.copyResult("root:"+trimmed, localStr, fmt.Sprintf("时间戳转换（%s）", unit), "复制", 95),
		}
	}
	return nil
}

// MatchScoped shows current timestamps when empty, or converts the entered timestamp/datetime.
func (f *Feature) MatchScoped(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return f.formatResults("now", f.now().In(f.location()), "当前")
	}
	if ts, unit, ok := parseUnixTimestamp(trimmed); ok {
		return f.formatResults("ts", ts.In(f.location()), unit)
	}
	if ts, ok := parseDateTime(trimmed, f.location()); ok {
		return f.formatResults("dt", ts.In(f.location()), "解析结果")
	}
	return nil
}

func (f *Feature) formatResults(prefix string, t time.Time, tag string) []feature.Result {
	sec := strconv.FormatInt(t.Unix(), 10)
	ms := strconv.FormatInt(t.UnixMilli(), 10)
	localFmt := t.Format("2006-01-02 15:04:05")
	utcFmt := t.UTC().Format("2006-01-02 15:04:05 UTC")
	rfc3339 := t.Format(time.RFC3339)

	return []feature.Result{
		f.copyResult(prefix+":local", localFmt, "本地时间 · "+tag, "复制", 100),
		f.copyResult(prefix+":sec", sec, "Unix 时间戳（秒）", "复制", 90),
		f.copyResult(prefix+":ms", ms, "Unix 时间戳（毫秒）", "复制", 85),
		f.copyResult(prefix+":rfc3339", rfc3339, "ISO 8601 / RFC3339", "复制", 80),
		f.copyResult(prefix+":utc", utcFmt, "UTC 时间", "复制", 75),
	}
}

func (f *Feature) copyResult(id, value, subtitle, meta string, score int) feature.Result {
	return feature.Result{
		ID:        FeatureID + ":" + id,
		FeatureID: FeatureID,
		Kind:      feature.ResultAction,
		Title:     value,
		Subtitle:  subtitle,
		Meta:      meta,
		IconSVG:   clockIconSVG,
		IconColor: accentColor,
		Score:     score,
		Execute: func() error {
			if f.copyText == nil {
				return nil
			}
			return f.copyText(value)
		},
	}
}

func (f *Feature) location() *time.Location {
	if f.loc != nil {
		return f.loc
	}
	return time.Local
}

func parseUnixTimestamp(s string) (time.Time, string, bool) {
	if len(s) == 0 {
		return time.Time{}, "", false
	}
	digits := s
	if digits[0] == '-' {
		digits = digits[1:]
	}
	if len(digits) < 9 || len(digits) > 19 {
		return time.Time{}, "", false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return time.Time{}, "", false
		}
	}
	val, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, "", false
	}

	switch {
	case len(digits) <= 10:
		return time.Unix(val, 0), "秒", true
	case len(digits) <= 13:
		return time.UnixMilli(val), "毫秒", true
	case len(digits) <= 16:
		return time.UnixMicro(val), "微秒", true
	default:
		return time.Unix(0, val), "纳秒", true
	}
}

var dateLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"2006/01/02",
}

func parseDateTime(s string, loc *time.Location) (time.Time, bool) {
	for _, layout := range dateLayouts {
		if layout == time.RFC3339 || layout == time.RFC3339Nano {
			if t, err := time.Parse(layout, s); err == nil {
				return t, true
			}
			continue
		}
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

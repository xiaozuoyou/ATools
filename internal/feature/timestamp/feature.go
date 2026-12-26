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

// Unit identifies the Unix timestamp precision selected in the converter UI.
type Unit int

const (
	UnitSeconds Unit = iota
	UnitMilliseconds
	UnitNanoseconds
)

// TimezoneOption describes one selectable timezone in the converter UI.
type TimezoneOption struct {
	Key        string
	Label      string
	FallbackTZ string
	OffsetSec  int
}

var timezoneOptions = []TimezoneOption{
	{Key: "Asia/Shanghai", Label: "北京时间 (UTC+8)", FallbackTZ: "CST", OffsetSec: 8 * 3600},
	{Key: "local", Label: "本地时区"},
	{Key: "UTC", Label: "UTC (UTC+0)", FallbackTZ: "UTC", OffsetSec: 0},
	{Key: "Asia/Tokyo", Label: "东京 (UTC+9)", FallbackTZ: "JST", OffsetSec: 9 * 3600},
	{Key: "America/New_York", Label: "纽约 (EST/EDT)", FallbackTZ: "EST", OffsetSec: -5 * 3600},
	{Key: "America/Los_Angeles", Label: "洛杉矶 (PST/PDT)", FallbackTZ: "PST", OffsetSec: -8 * 3600},
	{Key: "Europe/London", Label: "伦敦 (GMT/BST)", FallbackTZ: "GMT", OffsetSec: 0},
}

// TimezoneKeys returns all supported timezone keys in display order.
func TimezoneKeys() []string {
	out := make([]string, len(timezoneOptions))
	for i, opt := range timezoneOptions {
		out[i] = opt.Key
	}
	return out
}

// TimezoneLabel returns the display name for a timezone key.
func TimezoneLabel(key string) string {
	for _, opt := range timezoneOptions {
		if opt.Key == key {
			return opt.Label
		}
	}
	return key
}

// LoadTimezone resolves key into a *time.Location, falling back to a fixed offset if tzdata is missing.
func LoadTimezone(key string, localFallback *time.Location) *time.Location {
	if key == "local" {
		if localFallback != nil {
			return localFallback
		}
		return time.Local
	}
	if key == "UTC" {
		return time.UTC
	}
	if loc, err := time.LoadLocation(key); err == nil {
		return loc
	}
	for _, opt := range timezoneOptions {
		if opt.Key == key {
			return time.FixedZone(opt.FallbackTZ, opt.OffsetSec)
		}
	}
	if localFallback != nil {
		return localFallback
	}
	return time.Local
}

// FormatTimestamp formats t as a Unix timestamp in unit.
func FormatTimestamp(t time.Time, unit Unit) string {
	switch unit {
	case UnitMilliseconds:
		return strconv.FormatInt(t.UnixMilli(), 10)
	case UnitNanoseconds:
		return strconv.FormatInt(t.UnixNano(), 10)
	default:
		return strconv.FormatInt(t.Unix(), 10)
	}
}

// FormatDateTimeForUnit formats t in loc with precision matching unit.
func FormatDateTimeForUnit(t time.Time, loc *time.Location, unit Unit) string {
	if loc == nil {
		loc = time.Local
	}
	lt := t.In(loc)
	switch unit {
	case UnitMilliseconds:
		return lt.Format("2006-01-02 15:04:05.000")
	case UnitNanoseconds:
		return lt.Format("2006-01-02 15:04:05.000000000")
	default:
		return lt.Format("2006-01-02 15:04:05")
	}
}

// ParseTimestampWithUnit parses a numeric Unix timestamp strictly in the chosen unit.
func ParseTimestampWithUnit(raw string, unit Unit) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}
	val, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	switch unit {
	case UnitMilliseconds:
		return time.UnixMilli(val), true
	case UnitNanoseconds:
		return time.Unix(0, val), true
	default:
		return time.Unix(val, 0), true
	}
}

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
		Placeholder: "粘贴时间戳或日期快捷填入",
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

var _ feature.ContextMatcher = (*Feature)(nil)

// MatchInput recognizes Unix timestamps and datetime strings on the home launcher
// and proposes contextual entry suggestions carrying the payload into the converter.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	if trimmed == "" {
		return nil
	}
	loc := f.defaultDisplayLocation()

	if ts, unitName, ok := parseUnixTimestamp(trimmed); ok {
		u := unitFromLabel(unitName)
		preview := FormatDateTimeForUnit(ts, loc, u)
		payload := &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   trimmed,
			Action: "to-date",
		}
		return []feature.Result{{
			ID:        FeatureID + ":ctx:to-date",
			FeatureID: FeatureID,
			Kind:      feature.ResultEnter,
			Title:     "转换为时间",
			Subtitle:  fmt.Sprintf("%s（%s）", preview, unitName),
			Meta:      "时间戳转换",
			IconSVG:   clockIconSVG,
			IconColor: accentColor,
			Score:     150,
			Payload:   payload,
		}}
	}

	if ts, ok := parseDateTime(trimmed, loc); ok {
		sec := strconv.FormatInt(ts.Unix(), 10)
		payload := &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   trimmed,
			Action: "to-timestamp",
		}
		return []feature.Result{{
			ID:        FeatureID + ":ctx:to-timestamp",
			FeatureID: FeatureID,
			Kind:      feature.ResultEnter,
			Title:     "转换为时间戳",
			Subtitle:  fmt.Sprintf("%s（秒） · %s", sec, trimmed),
			Meta:      "时间戳转换",
			IconSVG:   clockIconSVG,
			IconColor: accentColor,
			Score:     150,
			Payload:   payload,
		}}
	}

	return nil
}

func (f *Feature) defaultDisplayLocation() *time.Location {
	if f.loc != nil && f.loc != time.Local {
		return f.loc
	}
	return LoadTimezone("Asia/Shanghai", f.location())
}

func unitFromLabel(unitName string) Unit {
	switch unitName {
	case "毫秒":
		return UnitMilliseconds
	case "纳秒":
		return UnitNanoseconds
	default:
		return UnitSeconds
	}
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

package version

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Current holds the application's CalVer version string (e.g. "v26.1227.1").
// It is initialized from the embedded root VERSION file and may also be
// overridden at link time with -ldflags "-X atools/internal/version.Current=...".
var Current = "dev"

// CalVer represents a date-based version in vYY.MMDD.R format.
type CalVer struct {
	Year    int // 2-digit year (00-99)
	Month   int // 1-12
	Day     int // 1-31
	Release int // >= 1
}

// String formats c in canonical vYY.MMDD.R form.
func (c CalVer) String() string {
	return fmt.Sprintf("v%02d.%02d%02d.%d", c.Year, c.Month, c.Day, c.Release)
}

// Short returns the version without its leading "v" (e.g. "26.1227.1"),
// suitable for macOS Info.plist CFBundleShortVersionString / CFBundleVersion.
func (c CalVer) Short() string {
	return strings.TrimPrefix(c.String(), "v")
}

// Short strips a leading "v" from a version string.
func Short(raw string) string {
	return strings.TrimPrefix(strings.TrimSpace(raw), "v")
}

// SetCurrent updates Current if raw is a non-empty valid version and Current
// was not already overridden via linker flags.
func SetCurrent(raw string) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return
	}
	if Current == "" || Current == "dev" {
		Current = v
	}
}

// Parse validates and parses a vYY.MMDD.R version string.
func Parse(raw string) (CalVer, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "v") {
		return CalVer{}, fmt.Errorf("version %q must start with 'v' (expected vYY.MMDD.R)", raw)
	}
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return CalVer{}, fmt.Errorf("version %q must have 3 dot-separated parts (expected vYY.MMDD.R)", raw)
	}
	if len(parts[0]) != 2 || len(parts[1]) != 4 || len(parts[2]) == 0 {
		return CalVer{}, fmt.Errorf("version %q does not match vYY.MMDD.R", raw)
	}

	yy, err := strconv.Atoi(parts[0])
	if err != nil || yy < 0 || yy > 99 {
		return CalVer{}, fmt.Errorf("invalid year in version %q", raw)
	}
	mm, err := strconv.Atoi(parts[1][:2])
	if err != nil {
		return CalVer{}, fmt.Errorf("invalid month in version %q", raw)
	}
	dd, err := strconv.Atoi(parts[1][2:])
	if err != nil {
		return CalVer{}, fmt.Errorf("invalid day in version %q", raw)
	}
	// Validate calendar date using 2000+yy (handles leap years accurately).
	date := time.Date(2000+yy, time.Month(mm), dd, 0, 0, 0, 0, time.UTC)
	if int(date.Month()) != mm || date.Day() != dd {
		return CalVer{}, fmt.Errorf("invalid calendar date in version %q", raw)
	}

	rel, err := strconv.Atoi(parts[2])
	if err != nil || rel < 1 || parts[2][0] == '0' {
		return CalVer{}, fmt.Errorf("invalid release number in version %q (must be >= 1)", raw)
	}

	return CalVer{
		Year:    yy,
		Month:   mm,
		Day:     dd,
		Release: rel,
	}, nil
}

// Next computes the next CalVer version for now based on the current version:
//   - same date as now: increment R by 1
//   - different date (or empty current): start at vYY.MMDD.1 for now
//   - future date in current relative to now: returns an error to avoid going backwards
func Next(current string, now time.Time) (string, error) {
	target := CalVer{
		Year:    now.Year() % 100,
		Month:   int(now.Month()),
		Day:     now.Day(),
		Release: 1,
	}

	trimmed := strings.TrimSpace(current)
	if trimmed == "" {
		return target.String(), nil
	}

	cur, err := Parse(trimmed)
	if err != nil {
		return "", err
	}

	curKey := cur.Year*10000 + cur.Month*100 + cur.Day
	targetKey := target.Year*10000 + target.Month*100 + target.Day
	if curKey > targetKey {
		return "", errors.New("current version date is ahead of target date")
	}
	if curKey == targetKey {
		target.Release = cur.Release + 1
	}
	return target.String(), nil
}

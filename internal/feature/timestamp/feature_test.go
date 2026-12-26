package timestampfeature

import (
	"testing"
	"time"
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

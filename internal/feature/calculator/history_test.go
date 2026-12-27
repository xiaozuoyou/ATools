package calculatorfeature

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calculator.json")
	if rows, err := load(path); err != nil || len(rows) > 0 {
		t.Fatal(rows, err)
	}
	var rows []entry
	for index := range 205 {
		rows = append(rows, entry{"1+1", float64(index), time.Unix(int64(index), 0).UTC()})
	}
	if err := save(path, rows); err != nil {
		t.Fatal(err)
	}
	got, err := load(path)
	if err != nil || !slices.Equal(got, rows[:200]) {
		t.Fatal(len(got), err)
	}
	if err := save(path, nil); err != nil {
		t.Fatal(err)
	}
	if rows, err := load(path); err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
}

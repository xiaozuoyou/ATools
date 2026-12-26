package feature

import (
	"slices"
	"testing"
)

type stubFeature struct {
	meta        Metadata
	matchFn     func(string) []Result
	matchScoped func(string) []Result
}

func (s stubFeature) Meta() Metadata { return s.meta }
func (s stubFeature) Match(q string) []Result {
	if s.matchFn == nil {
		return nil
	}
	return s.matchFn(q)
}
func (s stubFeature) MatchScoped(q string) []Result {
	if s.matchScoped == nil {
		return nil
	}
	return s.matchScoped(q)
}

func TestMatchKeywordsScoresExactPrefixContains(t *testing.T) {
	meta := Metadata{
		ID:       "clipboard",
		Name:     "剪贴板",
		Keywords: []string{"clip", "cb", "jqb"},
	}

	if score, ok := MatchKeywords(meta, "clip"); !ok || score != 100 {
		t.Fatalf("exact match = (%d, %v), want (100, true)", score, ok)
	}
	if score, ok := MatchKeywords(meta, "cl"); !ok || score != 85 {
		t.Fatalf("prefix match = (%d, %v), want (85, true)", score, ok)
	}
	if score, ok := MatchKeywords(meta, "贴板"); !ok || score != 70 {
		t.Fatalf("contains match = (%d, %v), want (70, true)", score, ok)
	}
	if _, ok := MatchKeywords(meta, "zzz"); ok {
		t.Fatal("unexpected match for zzz")
	}
}

func TestRegistryHomeToolsOrdersByRecentThenRegistration(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubFeature{meta: Metadata{ID: "clipboard", Name: "剪贴板"}})
	reg.Register(stubFeature{meta: Metadata{ID: "timestamp", Name: "时间戳"}})
	reg.Register(stubFeature{meta: Metadata{ID: "urlencode", Name: "URL"}})

	tools := reg.HomeTools([]string{"urlencode", "unknown", "clipboard"})
	var got []string
	for _, m := range tools {
		got = append(got, m.ID)
	}
	want := []string{"urlencode", "clipboard", "timestamp"}
	if !slices.Equal(got, want) {
		t.Fatalf("HomeTools = %v, want %v", got, want)
	}
}

func TestRegistrySearchRanksRootAndRoutesScoped(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubFeature{
		meta: Metadata{ID: "a", Name: "Alpha", Keywords: []string{"al"}},
		matchFn: func(string) []Result {
			return []Result{{ID: "a1", FeatureID: "a", Score: 50, Title: "low"}}
		},
		matchScoped: func(q string) []Result {
			return []Result{{ID: "as1", FeatureID: "a", Title: "scoped:" + q}}
		},
	})
	reg.Register(stubFeature{
		meta: Metadata{ID: "b", Name: "Beta"},
		matchFn: func(string) []Result {
			return []Result{{ID: "b1", FeatureID: "b", Score: 90, Title: "high"}}
		},
	})

	if empty := reg.Search("", ""); len(empty) != 0 {
		t.Fatalf("empty root query should return nil, got %+v", empty)
	}

	root := reg.Search("", "al")
	if len(root) != 3 || root[0].Kind != ResultEnter || root[0].FeatureID != "a" || root[1].ID != "b1" || root[2].ID != "a1" {
		t.Fatalf("root ranking = %+v", root)
	}

	scoped := reg.Search("a", "hello")
	if len(scoped) != 1 || scoped[0].Title != "scoped:hello" {
		t.Fatalf("scoped results = %+v", scoped)
	}
}

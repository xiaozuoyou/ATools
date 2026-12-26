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

func TestRegistryHomeToolsFiltersDisabledAndOrdersRecent(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubFeature{meta: Metadata{ID: "clipboard", Name: "剪贴板"}})
	reg.Register(stubFeature{meta: Metadata{ID: "timestamp", Name: "时间戳"}})
	reg.Register(stubFeature{meta: Metadata{ID: "urlencode", Name: "URL"}})

	// "timestamp" is disabled even though it was in recentIDs; must NOT appear.
	tools := reg.HomeTools([]string{"timestamp", "urlencode", "clipboard"}, []string{"clipboard", "urlencode"})
	var got []string
	for _, m := range tools {
		got = append(got, m.ID)
	}
	want := []string{MarketID, "urlencode", "clipboard"}
	if !slices.Equal(got, want) {
		t.Fatalf("HomeTools = %v, want %v", got, want)
	}
}

func TestRegistrySearchExcludesDisabledFeaturesAndIncludesMarket(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubFeature{
		meta: Metadata{ID: "a", Name: "Alpha", Keywords: []string{"al"}},
		matchFn: func(string) []Result {
			return []Result{{ID: "a1", FeatureID: "a", Score: 50, Title: "alpha-hit"}}
		},
		matchScoped: func(q string) []Result {
			return []Result{{ID: "as1", FeatureID: "a", Title: "scoped:" + q}}
		},
	})
	reg.Register(stubFeature{
		meta: Metadata{ID: "b", Name: "Beta", Keywords: []string{"al"}},
		matchFn: func(string) []Result {
			return []Result{{ID: "b1", FeatureID: "b", Score: 90, Title: "beta-hit"}}
		},
	})

	// Only "a" is enabled; "b" must be excluded from both root and scoped search.
	enabled := []string{"a"}
	root := reg.Search("", "al", enabled)
	if len(root) != 2 || root[0].FeatureID != "a" || root[1].ID != "a1" {
		t.Fatalf("root search with disabled b = %+v", root)
	}
	if scopedDisabled := reg.Search("b", "x", enabled); len(scopedDisabled) != 0 {
		t.Fatalf("scoped search for disabled feature should be empty, got %+v", scopedDisabled)
	}

	// Plugin Market itself is searchable in root even when all plugins are disabled.
	marketRes := reg.Search("", "插件", nil)
	if len(marketRes) != 1 || marketRes[0].FeatureID != MarketID {
		t.Fatalf("market search = %+v", marketRes)
	}

	// Catalog lists all plugins with accurate enabled flags and supports filtering.
	cat := reg.Catalog(enabled, "")
	if len(cat) != 2 || !cat[0].Enabled || cat[1].Enabled {
		t.Fatalf("Catalog = %+v", cat)
	}
	catFiltered := reg.Catalog(enabled, "beta")
	if len(catFiltered) != 1 || catFiltered[0].Meta.ID != "b" {
		t.Fatalf("filtered Catalog = %+v", catFiltered)
	}
}

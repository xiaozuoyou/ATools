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

type stubContextFeature struct {
	stubFeature
	matchInputFn func(InputPayload) []Result
}

func (s stubContextFeature) MatchInput(in InputPayload) []Result {
	if s.matchInputFn == nil {
		return nil
	}
	return s.matchInputFn(in)
}

type stubActionProvider func(InputPayload) []Result

func (fn stubActionProvider) MatchInput(in InputPayload) []Result { return fn(in) }

func TestSuggestionKeyAndContextFrequencyOrdering(t *testing.T) {
	if got := SuggestionKey(Result{ID: "imgcompress:ctx:compress", FeatureID: "imgcompress"}); got != "imgcompress" {
		t.Fatalf("plugin SuggestionKey = %q, want imgcompress", got)
	}
	if got := SuggestionKey(Result{ID: "quick:image:ocr"}); got != "quick:image:ocr" {
		t.Fatalf("quickaction SuggestionKey = %q, want quick:image:ocr", got)
	}

	reg := NewRegistry()
	reg.AddContextActionProvider(stubActionProvider(func(in InputPayload) []Result {
		if in.Kind != InputImage {
			return nil
		}
		return []Result{{ID: "quick:image:ocr", Kind: ResultAction, Title: "OCR", Score: 158}}
	}))
	reg.Register(stubContextFeature{
		stubFeature: stubFeature{
			meta: Metadata{ID: "imgcompress", Name: "图片压缩", Keywords: []string{"img"}},
			matchFn: func(string) []Result {
				return []Result{{ID: "imgcompress:hit", FeatureID: "imgcompress", Kind: ResultEnter, Title: "压缩", Score: 120}}
			},
		},
		matchInputFn: func(in InputPayload) []Result {
			if in.Kind == InputImage {
				return []Result{{ID: "imgcompress:ctx", FeatureID: "imgcompress", Kind: ResultEnter, Title: "图片压缩", Score: 160}}
			}
			return nil
		},
	})
	reg.Register(stubContextFeature{
		stubFeature: stubFeature{
			meta: Metadata{ID: "imgconvert", Name: "图片格式转换", Keywords: []string{"img"}},
		},
		matchInputFn: func(in InputPayload) []Result {
			if in.Kind == InputImage {
				return []Result{{ID: "imgconvert:ctx", FeatureID: "imgconvert", Kind: ResultEnter, Title: "图片格式转换", Score: 159}}
			}
			return nil
		},
	})
	reg.Register(stubContextFeature{
		stubFeature: stubFeature{
			meta: Metadata{ID: "removebg", Name: "去除背景", Keywords: []string{"img"}},
			matchScoped: func(q string) []Result {
				return []Result{{ID: "scoped:1", FeatureID: "removebg", Score: 50, Title: q}}
			},
		},
		matchInputFn: func(in InputPayload) []Result {
			if in.Kind == InputImage {
				return []Result{{ID: "removebg:ctx", FeatureID: "removebg", Kind: ResultEnter, Title: "去除背景", Score: 155}}
			}
			return nil
		},
	})

	enabled := []string{"imgcompress", "imgconvert", "removebg"}
	imgInput := InputPayload{Kind: InputImage, ImageData: []byte{1, 2, 3}}

	keysOf := func(res []Result) []string {
		out := make([]string, len(res))
		for i, r := range res {
			out[i] = SuggestionKey(r)
		}
		return out
	}

	// Default order (zero counts): pure Score descending.
	counts := map[string]int{}
	reg.SetSuggestionUsage(func(k string) int { return counts[k] })

	wantDefault := []string{"imgcompress", "imgconvert", "quick:image:ocr", "removebg"}
	if got := keysOf(reg.SearchInput("", imgInput, "", enabled)); !slices.Equal(got, wantDefault) {
		t.Fatalf("default SearchInput order = %v, want %v", got, wantDefault)
	}
	if got := keysOf(reg.SearchContext(imgInput, enabled)); !slices.Equal(got, wantDefault) {
		t.Fatalf("default SearchContext order = %v, want %v", got, wantDefault)
	}

	// Higher usage count moves suggestions ahead; equal counts preserve Score descending.
	counts["quick:image:ocr"] = 3
	counts["removebg"] = 1
	counts["imgconvert"] = 1
	wantRanked := []string{"quick:image:ocr", "imgconvert", "removebg", "imgcompress"}
	if got := keysOf(reg.SearchInput("", imgInput, "", enabled)); !slices.Equal(got, wantRanked) {
		t.Fatalf("ranked SearchInput order = %v, want %v", got, wantRanked)
	}
	if got := keysOf(reg.SearchContext(imgInput, enabled)); !slices.Equal(got, wantRanked) {
		t.Fatalf("ranked SearchContext order = %v, want %v", got, wantRanked)
	}

	// Plain text search is unaffected by contextual suggestion usage counts:
	// exact keyword match "img" gives all three Score 150, preserving registration order.
	textRes := reg.Search("", "img", enabled)
	if len(textRes) != 3 || textRes[0].FeatureID != "imgcompress" || textRes[1].FeatureID != "imgconvert" || textRes[2].FeatureID != "removebg" {
		t.Fatalf("plain text search order should ignore suggestion usage, got %+v", textRes)
	}
}

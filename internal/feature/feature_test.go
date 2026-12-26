package feature

import "testing"

type stubFeature struct {
	meta        Metadata
	matchFn     func(string) []Result
	matchScoped func(string) []Result
}

func (s stubFeature) Meta() Metadata               { return s.meta }
func (s stubFeature) Match(q string) []Result      { return s.matchFn(q) }
func (s stubFeature) MatchScoped(q string) []Result { return s.matchScoped(q) }

func TestMatchKeywordsScoresExactPrefixContains(t *testing.T) {
	meta := Metadata{
		ID:       "clipboard",
		Name:     "剪贴板历史",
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

func TestRegistrySearchRanksRootAndRoutesScoped(t *testing.T) {
	reg := NewRegistry()
	reg.Register(stubFeature{
		meta: Metadata{ID: "a", Name: "Alpha"},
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
		matchScoped: func(string) []Result { return nil },
	})

	root := reg.Search("", "test")
	if len(root) != 2 || root[0].ID != "b1" || root[1].ID != "a1" {
		t.Fatalf("root ranking = %+v", root)
	}

	scoped := reg.Search("a", "hello")
	if len(scoped) != 1 || scoped[0].Title != "scoped:hello" {
		t.Fatalf("scoped results = %+v", scoped)
	}
}

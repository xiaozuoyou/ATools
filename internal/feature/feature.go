package feature

import (
	"cmp"
	"slices"
	"strings"
)

// ResultKind defines how the launcher handles activating a Result.
type ResultKind string

const (
	// ResultEnter switches the universal input box into the feature's dedicated tool view.
	ResultEnter ResultKind = "enter"
	// ResultAction runs the result's Execute callback and hides the launcher.
	ResultAction ResultKind = "action"
)

// Metadata describes a registered ATools mini-tool.
type Metadata struct {
	ID          string
	Name        string
	Keywords    []string
	Placeholder string
	IconSVG     []byte
	Color       string // Hex color for the rounded tool icon badge, e.g. "#3B82F6"
}

// Equal compares Metadata by rendered identity and display properties.
func (m Metadata) Equal(other Metadata) bool {
	return m.ID == other.ID &&
		m.Name == other.Name &&
		m.Placeholder == other.Placeholder &&
		m.Color == other.Color
}

// Result is one candidate row displayed by the launcher list (root search or scoped tool view).
type Result struct {
	ID        string
	FeatureID string
	Kind      ResultKind
	Title     string
	Subtitle  string
	Meta      string
	IconSVG   []byte
	IconColor string
	ImageKey  string
	LoadImage func() ([]byte, error)
	Score     int
	Execute   func() error
}

// Equal compares two results by their rendered identity and content.
func (r Result) Equal(other Result) bool {
	return r.ID == other.ID &&
		r.FeatureID == other.FeatureID &&
		r.Kind == other.Kind &&
		r.Title == other.Title &&
		r.Subtitle == other.Subtitle &&
		r.Meta == other.Meta &&
		r.IconColor == other.IconColor &&
		r.ImageKey == other.ImageKey &&
		r.Score == other.Score
}

// Feature is the unified extension interface for all ATools capabilities.
type Feature interface {
	Meta() Metadata
	// Match produces instant candidate results for non-empty root search queries.
	// Features do NOT need to return their own keyword entry unless adding custom
	// metadata; Registry automatically matches feature names/keywords as well.
	Match(query string) []Result
	// MatchScoped produces results when the user has entered this feature's view.
	MatchScoped(query string) []Result
}

// MatchKeywords scores how well query matches a feature's Name or Keywords.
func MatchKeywords(meta Metadata, query string) (int, bool) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return 0, false
	}

	candidates := make([]string, 0, len(meta.Keywords)+1)
	if meta.Name != "" {
		candidates = append(candidates, meta.Name)
	}
	candidates = append(candidates, meta.Keywords...)

	best := 0
	for _, raw := range candidates {
		cand := strings.ToLower(strings.TrimSpace(raw))
		if cand == "" {
			continue
		}
		switch {
		case cand == q:
			best = max(best, 100)
		case strings.HasPrefix(cand, q):
			best = max(best, 85)
		case strings.Contains(cand, q):
			best = max(best, 70)
		}
	}
	return best, best > 0
}

// EnterResult builds a standard ResultEnter row for a feature.
func EnterResult(meta Metadata, metaText string, score int) Result {
	return Result{
		ID:        "feature:" + meta.ID,
		FeatureID: meta.ID,
		Kind:      ResultEnter,
		Title:     meta.Name,
		Meta:      metaText,
		IconSVG:   meta.IconSVG,
		IconColor: meta.Color,
		Score:     score,
	}
}

// Registry manages registered features, MRU ordering, and root/scoped search.
type Registry struct {
	features []Feature
	byID     map[string]Feature
}

// NewRegistry creates an empty feature registry.
func NewRegistry() *Registry {
	return &Registry{
		byID: map[string]Feature{},
	}
}

// Register adds a feature to the registry. Panics if its ID is empty or duplicate.
func (r *Registry) Register(f Feature) {
	meta := f.Meta()
	if meta.ID == "" {
		panic("feature: empty feature ID")
	}
	if _, exists := r.byID[meta.ID]; exists {
		panic("feature: duplicate feature ID " + meta.ID)
	}
	r.features = append(r.features, f)
	r.byID[meta.ID] = f
}

// Get looks up a feature by ID.
func (r *Registry) Get(id string) (Feature, bool) {
	f, ok := r.byID[id]
	return f, ok
}

// All returns all registered features in registration order.
func (r *Registry) All() []Feature {
	return slices.Clone(r.features)
}

// HomeTools returns all registered tools ordered by recentIDs (MRU first),
// followed by any remaining tools in registration order.
func (r *Registry) HomeTools(recentIDs []string) []Metadata {
	out := make([]Metadata, 0, len(r.features))
	added := make(map[string]struct{}, len(r.features))

	for _, id := range recentIDs {
		if f, ok := r.byID[id]; ok {
			if _, seen := added[id]; !seen {
				added[id] = struct{}{}
				out = append(out, f.Meta())
			}
		}
	}
	for _, f := range r.features {
		meta := f.Meta()
		if _, seen := added[meta.ID]; !seen {
			added[meta.ID] = struct{}{}
			out = append(out, meta)
		}
	}
	return out
}

// Search queries either a single scoped feature or all registered features for a root query.
func (r *Registry) Search(activeFeatureID, query string) []Result {
	if activeFeatureID != "" {
		f, ok := r.byID[activeFeatureID]
		if !ok {
			return nil
		}
		return f.MatchScoped(query)
	}

	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return nil
	}

	var all []Result
	for _, f := range r.features {
		meta := f.Meta()
		matches := f.Match(trimmed)
		hasEntry := slices.ContainsFunc(matches, func(res Result) bool {
			return res.Kind == ResultEnter && res.FeatureID == meta.ID
		})
		if !hasEntry {
			if score, ok := MatchKeywords(meta, trimmed); ok {
				all = append(all, EnterResult(meta, "功能", score+50))
			}
		}
		all = append(all, matches...)
	}
	slices.SortStableFunc(all, func(a, b Result) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return all
}

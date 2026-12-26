package feature

import (
	"cmp"
	"slices"
	"strings"
)

// ResultKind defines how the launcher handles activating a Result.
type ResultKind string

const (
	// ResultEnter switches the universal input box into the feature's scoped mode.
	ResultEnter ResultKind = "enter"
	// ResultAction runs the result's Execute callback and hides the launcher.
	ResultAction ResultKind = "action"
)

// Metadata describes a registered ATools feature.
type Metadata struct {
	ID          string
	Name        string
	Keywords    []string
	Placeholder string
	IconSVG     []byte
}

// Result is one candidate row displayed by the universal launcher.
type Result struct {
	ID        string
	FeatureID string
	Kind      ResultKind
	Title     string
	Subtitle  string
	Meta      string
	IconSVG   []byte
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
		r.ImageKey == other.ImageKey &&
		r.Score == other.Score
}

// Feature is the unified extension interface for all ATools capabilities
// (clipboard history now; translation, timestamp, image compression, random
// generation, etc. in future releases).
type Feature interface {
	Meta() Metadata
	// Match produces results for root-level universal search (including empty query).
	Match(query string) []Result
	// MatchScoped produces results when the user has entered this feature's mode.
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

// Registry manages registered features and dispatches root/scoped queries.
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

// Search queries either a single scoped feature or all registered features.
func (r *Registry) Search(activeFeatureID, query string) []Result {
	if activeFeatureID != "" {
		f, ok := r.byID[activeFeatureID]
		if !ok {
			return nil
		}
		return f.MatchScoped(query)
	}

	var all []Result
	for _, f := range r.features {
		all = append(all, f.Match(query)...)
	}
	slices.SortStableFunc(all, func(a, b Result) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return all
}

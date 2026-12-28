package feature

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"atools/internal/icons"
)

// MarketID is the reserved system feature ID for the built-in Plugin Market view.
const MarketID = "market"

// MarketMetadata returns metadata for the always-available Plugin Market entry.
func MarketMetadata(ver string) Metadata {
	return Metadata{
		ID:            MarketID,
		Name:          "插件市场",
		Description:   "管理并启用内置官方小工具",
		Version:       ver,
		Keywords:      []string{"插件市场", "插件", "市场", "应用市场", "商店", "plugin", "plugins", "market", "store", "cj"},
		Placeholder:   "搜索内置插件…",
		IconPNG:       icons.PNG("market"),
		BuiltInSystem: true,
	}
}

// ResultKind defines how the launcher handles activating a Result.
type ResultKind string

const (
	// ResultEnter switches the universal input box into the feature's dedicated tool view.
	ResultEnter ResultKind = "enter"
	// ResultAction runs the result's Execute callback and hides the launcher.
	ResultAction ResultKind = "action"
	// ResultStatus displays a passive, non-selectable status row (such as background loading).
	ResultStatus ResultKind = "status"
)

// AsyncAction runs work off the UI thread (managed by internal/async.Runner) and
// optionally applies its result on the main thread (such as writing to clipboard),
// returning a transient toast message on success.
type AsyncAction struct {
	BusyMeta string
	Run      func(ctx context.Context) (onMain func() (toastMsg string, err error), err error)
}

// Metadata describes a registered ATools plugin / mini-tool.
// Structured with ID, Name, Description, Icon, Version, and enablement flags so
// external plugin packages can later plug into the same catalog model.
type Metadata struct {
	ID             string
	Name           string
	Description    string
	Version        string
	Keywords       []string
	Placeholder    string
	IconPNG        []byte // 256×256 transparent PNG icon from internal/icons
	DefaultEnabled bool
	BuiltInSystem  bool
}

// Equal compares Metadata by rendered identity and display properties.
func (m Metadata) Equal(other Metadata) bool {
	return m.ID == other.ID &&
		m.Name == other.Name &&
		m.Description == other.Description &&
		m.Version == other.Version &&
		m.Placeholder == other.Placeholder &&
		m.DefaultEnabled == other.DefaultEnabled &&
		m.BuiltInSystem == other.BuiltInSystem
}

// CatalogEntry combines a plugin's Metadata with its live enabled state for the Plugin Market.
type CatalogEntry struct {
	Meta    Metadata
	Enabled bool
}

// Equal compares two catalog entries.
func (c CatalogEntry) Equal(other CatalogEntry) bool {
	return c.Enabled == other.Enabled && c.Meta.Equal(other.Meta)
}

// InputKind classifies content entered or pasted on the home launcher.
type InputKind string

const (
	InputNone  InputKind = ""
	InputText  InputKind = "text"
	InputImage InputKind = "image"
)

// ImageAttachment represents a single image pasted from clipboard or loaded from disk.
type ImageAttachment struct {
	Data       []byte
	Name       string
	SourcePath string // non-empty when backed by a disk file (enables overwrite-in-place)
	Width      int
	Height     int
	Key        string
}

// InputPayload carries typed/pasted text or attached image(s) from the home screen
// into a matched tool so the tool can prefill or process them immediately.
type InputPayload struct {
	Kind      InputKind
	Text      string
	ImageData []byte
	ImageName string
	ImagePath string
	ImageW    int
	ImageH    int
	ImageKey  string
	Images    []ImageAttachment
	Action    string // optional action hint such as "to-timestamp", "to-date", "compress"
}

// Attachments returns all attached images in this payload (normalizing single-image fields).
func (p *InputPayload) Attachments() []ImageAttachment {
	if p == nil || p.Kind != InputImage {
		return nil
	}
	if len(p.Images) > 0 {
		return p.Images
	}
	if len(p.ImageData) == 0 {
		return nil
	}
	return []ImageAttachment{{
		Data:       p.ImageData,
		Name:       p.ImageName,
		SourcePath: p.ImagePath,
		Width:      p.ImageW,
		Height:     p.ImageH,
		Key:        p.ImageKey,
	}}
}

// Clone returns a deep copy of the payload suitable for handing to an independent view.
func (p *InputPayload) Clone() *InputPayload {
	if p == nil {
		return nil
	}
	cp := *p
	cp.ImageData = slices.Clone(p.ImageData)
	if len(p.Images) > 0 {
		cp.Images = make([]ImageAttachment, len(p.Images))
		for i, att := range p.Images {
			att.Data = slices.Clone(att.Data)
			cp.Images[i] = att
		}
	}
	return &cp
}

// Equal compares two InputPayloads by identity and display fields.
func (p *InputPayload) Equal(other *InputPayload) bool {
	if p == nil || other == nil {
		return p == other
	}
	return p.Kind == other.Kind &&
		p.Text == other.Text &&
		p.ImageName == other.ImageName &&
		p.ImagePath == other.ImagePath &&
		p.ImageW == other.ImageW &&
		p.ImageH == other.ImageH &&
		p.ImageKey == other.ImageKey &&
		p.Action == other.Action &&
		len(p.ImageData) == len(other.ImageData) &&
		len(p.Images) == len(other.Images)
}

// Result is one candidate row displayed by the launcher list (root search or scoped tool view).
type Result struct {
	ID        string
	FeatureID string
	Kind      ResultKind
	Title     string
	Subtitle  string
	Meta      string
	IconPNG   []byte // 256×256 transparent PNG icon from internal/icons
	ImageKey  string
	LoadImage func() ([]byte, error)
	Score     int
	Payload   *InputPayload
	Execute   func() error
	Async     *AsyncAction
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
		r.Score == other.Score &&
		r.Payload.Equal(other.Payload)
}

// Feature is the unified extension interface for all ATools capabilities.
type Feature interface {
	Meta() Metadata
	// Match produces instant candidate results for non-empty root search queries.
	Match(query string) []Result
	// MatchScoped produces results when the user has entered this feature's view.
	MatchScoped(query string) []Result
}

// ContextMatcher is an optional interface implemented by features that inspect
// typed/pasted text or images on the home launcher and propose contextual entry actions.
type ContextMatcher interface {
	Feature
	MatchInput(input InputPayload) []Result
}

// ContextActionProvider produces system-level contextual actions (e.g. reveal/open local path,
// open URL in browser, quick color/base64/math helpers) that work regardless of plugin
// enablement and do not appear as home tiles or in the Plugin Market.
type ContextActionProvider interface {
	MatchInput(input InputPayload) []Result
}

// ViewHost exposes minimal launcher services to a CustomViewFeature.
type ViewHost struct {
	InitialInput *InputPayload
	Hide         func()
	// Detached reports that the feature is hosted in an independent detached window
	// rather than the main launcher panel.
	Detached bool
}

// CustomViewFeature is an optional interface for tools that render an interactive
// native UI panel instead of the generic result list once entered.
type CustomViewFeature interface {
	Feature
	RenderView(host ViewHost)
}

// ScopedTab defines a category filter tab rendered above a scoped tool's result list.
type ScopedTab struct {
	ID    string
	Label string
}

// ScopedTabFeature is an optional interface for list-based tools that support
// category tab filtering (e.g. Clipboard: 全部 / 文本 / 图片 / 文件).
type ScopedTabFeature interface {
	Feature
	ScopedTabs() []ScopedTab
	MatchScopedTab(tabID, query string) []Result
}

// MatchKeywords scores how well query matches a feature's Name, Keywords, or Description.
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
		IconPNG:   meta.IconPNG,
		Score:     score,
	}
}

// SuggestionKey returns the stable usage-counting key for a contextual suggestion:
// plugin suggestions use FeatureID, while system-level quick actions use ID.
func SuggestionKey(res Result) string {
	if id := strings.TrimSpace(res.FeatureID); id != "" {
		return id
	}
	return strings.TrimSpace(res.ID)
}

// Registry manages registered features, MRU ordering, plugin enablement, and search.
type Registry struct {
	features        []Feature
	byID            map[string]Feature
	contextActions  []ContextActionProvider
	market          Metadata
	suggestionUsage func(key string) int
}

// NewRegistry creates an empty feature registry with the built-in Plugin Market metadata.
func NewRegistry() *Registry {
	return &Registry{
		byID:   map[string]Feature{},
		market: MarketMetadata(""),
	}
}

// AddContextActionProvider registers a system-level contextual action provider.
func (r *Registry) AddContextActionProvider(p ContextActionProvider) {
	if p == nil {
		return
	}
	r.contextActions = append(r.contextActions, p)
}

// SetSuggestionUsage configures a lookup function returning historical execution counts
// for contextual suggestion keys (see SuggestionKey). Contextual suggestions are ordered
// by count descending, falling back to Score descending when counts tie (including zero).
// Passing nil disables frequency-based ordering.
func (r *Registry) SetSuggestionUsage(countFn func(key string) int) {
	r.suggestionUsage = countFn
}

func (r *Registry) sortContextResults(all []Result) {
	countFn := r.suggestionUsage
	if countFn == nil {
		slices.SortStableFunc(all, func(a, b Result) int {
			return cmp.Compare(b.Score, a.Score)
		})
		return
	}
	counts := make(map[string]int, len(all))
	for _, res := range all {
		if key := SuggestionKey(res); key != "" {
			if _, ok := counts[key]; !ok {
				counts[key] = countFn(key)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b Result) int {
		if c := cmp.Compare(counts[SuggestionKey(b)], counts[SuggestionKey(a)]); c != 0 {
			return c
		}
		return cmp.Compare(b.Score, a.Score)
	})
}

// SetMarketVersion updates the displayed version on the Plugin Market entry.
func (r *Registry) SetMarketVersion(ver string) {
	r.market = MarketMetadata(ver)
}

// MarketMeta returns the Plugin Market metadata.
func (r *Registry) MarketMeta() Metadata {
	return r.market
}

// Register adds a feature to the registry. Panics if its ID is empty, reserved, or duplicate.
func (r *Registry) Register(f Feature) {
	meta := f.Meta()
	if meta.ID == "" {
		panic("feature: empty feature ID")
	}
	if meta.ID == MarketID {
		panic("feature: reserved feature ID " + MarketID)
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

// MetaByID returns Metadata for either the built-in Plugin Market or a registered feature.
func (r *Registry) MetaByID(id string) (Metadata, bool) {
	if id == MarketID {
		return r.market, true
	}
	f, ok := r.byID[id]
	if !ok {
		return Metadata{}, false
	}
	return f.Meta(), true
}

// All returns all registered features in registration order.
func (r *Registry) All() []Feature {
	return slices.Clone(r.features)
}

// Catalog returns all toggleable plugins for the Plugin Market, filtered by query.
func (r *Registry) Catalog(enabledIDs []string, query string) []CatalogEntry {
	enabled := toSet(enabledIDs)
	q := strings.ToLower(strings.TrimSpace(query))

	out := make([]CatalogEntry, 0, len(r.features))
	for _, f := range r.features {
		meta := f.Meta()
		if meta.BuiltInSystem {
			continue
		}
		if q != "" {
			_, kwMatch := MatchKeywords(meta, q)
			descMatch := strings.Contains(strings.ToLower(meta.Description), q)
			if !kwMatch && !descMatch {
				continue
			}
		}
		_, isEnabled := enabled[meta.ID]
		out = append(out, CatalogEntry{Meta: meta, Enabled: isEnabled})
	}
	return out
}

// HomeTools returns the tools displayed on the home screen:
// Plugin Market first, followed by enabled tools ordered by recentIDs (MRU first),
// remaining enabled tools in registration order, and fixed BuiltInSystem tools (such as Settings).
// Disabled non-system tools are excluded.
func (r *Registry) HomeTools(recentIDs, enabledIDs []string) []Metadata {
	enabled := toSet(enabledIDs)
	out := make([]Metadata, 0, len(r.features)+1)
	out = append(out, r.market)

	added := map[string]struct{}{MarketID: {}}
	for _, id := range recentIDs {
		if _, ok := enabled[id]; !ok {
			continue
		}
		if f, ok := r.byID[id]; ok {
			meta := f.Meta()
			if meta.BuiltInSystem {
				continue
			}
			if _, seen := added[id]; !seen {
				added[id] = struct{}{}
				out = append(out, meta)
			}
		}
	}
	for _, f := range r.features {
		meta := f.Meta()
		if meta.BuiltInSystem {
			continue
		}
		if _, ok := enabled[meta.ID]; !ok {
			continue
		}
		if _, seen := added[meta.ID]; !seen {
			added[meta.ID] = struct{}{}
			out = append(out, meta)
		}
	}
	for _, f := range r.features {
		meta := f.Meta()
		if !meta.BuiltInSystem {
			continue
		}
		if _, seen := added[meta.ID]; !seen {
			added[meta.ID] = struct{}{}
			out = append(out, meta)
		}
	}
	return out
}

// Search queries either a single scoped feature or all enabled features (plus Plugin Market)
// for a text query. Disabled features never appear in root or scoped search.
func (r *Registry) Search(activeFeatureID, query string, enabledIDs []string) []Result {
	var input InputPayload
	if strings.TrimSpace(query) != "" {
		input = InputPayload{Kind: InputText, Text: query}
	}
	return r.SearchInput(activeFeatureID, input, query, enabledIDs)
}

// SearchContext runs only contextual matchers (system ContextActionProviders and enabled
// ContextMatcher plugins) against input without plain keyword matching. Used on launcher wake
// to surface smart suggestions for clipboard content while leaving ordinary text on the home grid.
func (r *Registry) SearchContext(input InputPayload, enabledIDs []string) []Result {
	if input.Kind == InputNone {
		return nil
	}
	enabled := toSet(enabledIDs)
	var all []Result

	for _, provider := range r.contextActions {
		all = append(all, provider.MatchInput(input)...)
	}
	for _, f := range r.features {
		meta := f.Meta()
		if !meta.BuiltInSystem {
			if _, ok := enabled[meta.ID]; !ok {
				continue
			}
		}
		cm, ok := f.(ContextMatcher)
		if !ok {
			continue
		}
		all = append(all, cm.MatchInput(input)...)
	}

	r.sortContextResults(all)
	return all
}

// SearchScopedTab queries a scoped feature restricted to a specific category tab.
func (r *Registry) SearchScopedTab(activeFeatureID, tabID, query string, enabledIDs []string) []Result {
	if activeFeatureID == "" || activeFeatureID == MarketID {
		return nil
	}
	f, ok := r.byID[activeFeatureID]
	if !ok {
		return nil
	}
	if !f.Meta().BuiltInSystem {
		enabled := toSet(enabledIDs)
		if _, ok := enabled[activeFeatureID]; !ok {
			return nil
		}
	}
	if tf, ok := f.(ScopedTabFeature); ok && tabID != "" {
		return tf.MatchScopedTab(tabID, query)
	}
	return f.MatchScoped(query)
}

// SearchInput queries either a single scoped feature or all enabled features using
// typed text and/or an attached contextual payload (such as a pasted image).
// Disabled features never appear in suggestions or search results.
func (r *Registry) SearchInput(activeFeatureID string, input InputPayload, query string, enabledIDs []string) []Result {
	enabled := toSet(enabledIDs)
	if activeFeatureID != "" {
		if activeFeatureID == MarketID {
			return nil
		}
		f, ok := r.byID[activeFeatureID]
		if !ok {
			return nil
		}
		if !f.Meta().BuiltInSystem {
			if _, ok := enabled[activeFeatureID]; !ok {
				return nil
			}
		}
		return f.MatchScoped(query)
	}

	trimmed := strings.TrimSpace(query)
	if input.Kind == InputNone && trimmed == "" {
		return nil
	}

	if input.Kind == InputImage {
		var all []Result
		lowerQuery := strings.ToLower(trimmed)
		for _, provider := range r.contextActions {
			for _, res := range provider.MatchInput(input) {
				if trimmed != "" &&
					!strings.Contains(strings.ToLower(res.Title), lowerQuery) &&
					!strings.Contains(strings.ToLower(res.Meta), lowerQuery) {
					continue
				}
				all = append(all, res)
			}
		}
		for _, f := range r.features {
			meta := f.Meta()
			if _, ok := enabled[meta.ID]; !ok {
				continue
			}
			cm, ok := f.(ContextMatcher)
			if !ok {
				continue
			}
			for _, res := range cm.MatchInput(input) {
				if trimmed != "" {
					_, kwOK := MatchKeywords(meta, trimmed)
					titleOK := strings.Contains(strings.ToLower(res.Title), strings.ToLower(trimmed))
					if !kwOK && !titleOK {
						continue
					}
				}
				all = append(all, res)
			}
		}
		r.sortContextResults(all)
		return all
	}

	textPayload := input
	if textPayload.Kind == InputNone {
		textPayload = InputPayload{Kind: InputText, Text: trimmed}
	}

	var all []Result
	for _, provider := range r.contextActions {
		all = append(all, provider.MatchInput(textPayload)...)
	}

	if score, ok := MatchKeywords(r.market, trimmed); ok {
		all = append(all, EnterResult(r.market, "内置", score+55))
	}

	for _, f := range r.features {
		meta := f.Meta()
		if !meta.BuiltInSystem {
			if _, ok := enabled[meta.ID]; !ok {
				continue
			}
		}
		var matches []Result
		if cm, ok := f.(ContextMatcher); ok {
			matches = cm.MatchInput(textPayload)
		} else {
			matches = f.Match(trimmed)
		}
		hasPlainEntry := slices.ContainsFunc(matches, func(res Result) bool {
			return res.Kind == ResultEnter && res.FeatureID == meta.ID && res.Payload == nil
		})
		if !hasPlainEntry {
			if score, ok := MatchKeywords(meta, trimmed); ok {
				tag := "功能"
				if meta.BuiltInSystem {
					tag = "内置"
				}
				all = append(all, EnterResult(meta, tag, score+50))
			}
		}
		all = append(all, matches...)
	}
	slices.SortStableFunc(all, func(a, b Result) int {
		return cmp.Compare(b.Score, a.Score)
	})
	return all
}

func toSet(ids []string) map[string]struct{} {
	m := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

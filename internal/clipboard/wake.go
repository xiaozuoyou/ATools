package clipboard

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"atools/internal/history"
)

type Snapshot struct {
	Files   []string
	Image   []byte
	Text    string
	Consume func()
}

type wakeState struct {
	Revision     string
	Observed     time.Time
	Consumed     bool
	CheckHistory bool
}

type WakeTracker struct {
	path     string
	maxAge   time.Duration
	now      func() time.Time
	revision func() string
	store    *history.Store
	state    *wakeState
}

func NewWakeTracker(dir string, maxAge time.Duration, now func() time.Time, revision func() string, store *history.Store) *WakeTracker {
	tracker := &WakeTracker{path: filepath.Join(dir, "clipboard-context.json"), maxAge: maxAge, now: now, revision: revision, store: store}
	current := revision()
	var saved wakeState
	data, err := os.ReadFile(tracker.path)
	valid := err == nil && json.Unmarshal(data, &saved) == nil && saved.Revision != "" && !saved.Observed.IsZero()
	if valid && saved.Revision == current {
		tracker.state = &saved
	} else {
		tracker.state = &wakeState{Revision: current, Observed: now(), CheckHistory: !valid || current == ""}
		tracker.save()
	}
	return tracker
}

func (tracker *WakeTracker) save() {
	if tracker.state.Revision == "" {
		return
	}
	data, err := json.Marshal(tracker.state)
	tmp := tracker.path + ".tmp"
	if err == nil {
		err = os.WriteFile(tmp, data, 0600)
	}
	if err == nil {
		err = os.Rename(tmp, tracker.path)
	}
	if err != nil {
		log.Printf("save clipboard context: %v", err)
	}
}

func (tracker *WakeTracker) Changed() {
	tracker.observe(tracker.revision())
}

func (tracker *WakeTracker) observe(current string) {
	if current != "" && current == tracker.state.Revision {
		return
	}
	tracker.state = &wakeState{Revision: current, Observed: tracker.now()}
	tracker.save()
}

func (tracker *WakeTracker) Read(read func() *Snapshot) *Snapshot {
	if current := tracker.revision(); current != "" {
		tracker.observe(current)
	}
	state := tracker.state
	if state.Consumed || tracker.now().Sub(state.Observed) > tracker.maxAge {
		return nil
	}
	snap := read()
	if snap == nil || tracker.revision() != state.Revision {
		return nil
	}
	if state.CheckHistory {
		state.CheckHistory = false
		if tracker.store != nil {
			if updated := snap.lastCopy(tracker.store.Items()); !updated.IsZero() && updated.Before(state.Observed) {
				state.Observed = updated
			}
		}
		tracker.save()
	}
	if tracker.now().Sub(state.Observed) > tracker.maxAge {
		return nil
	}
	result := *snap
	result.Consume = func() {
		if tracker.state == state && !state.Consumed {
			state.Consumed = true
			tracker.save()
		}
	}
	return &result
}

func (snap *Snapshot) lastCopy(items []history.Item) time.Time {
	var kind history.Kind
	var hash string
	switch {
	case len(snap.Files) > 0:
		kind, hash = history.KindFiles, history.HashFiles(snap.Files)
	case len(snap.Image) > 0:
		kind, hash = history.KindImage, history.HashBytes(snap.Image)
	default:
		kind, hash = history.KindText, history.HashBytes([]byte(snap.Text))
	}
	for _, item := range items {
		if item.Kind == kind && item.Hash == hash {
			return item.UpdatedAt
		}
	}
	return time.Time{}
}

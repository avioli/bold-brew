package services

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bbrew/internal/config"
)

// New packages
//
// Homebrew's own record of what is new is one update deep: when installing
// from the API (the default), `brew update` moves {formula,cask}_names.txt in
// $(brew --cache)/api to *_names.before.txt before fetching new data, and
// update-report diffs the two files. Anything else that runs `brew update`
// (another app checking hourly, a cron job) rotates that baseline, so the diff
// is usually empty by the time bbrew starts.
//
// So bbrew keeps its own record, new-packages.json in the config directory:
// the time it first saw each name, and when bbrew was last started. A package
// is new when it was first seen after the cutoff: now minus the window, or the
// previous visit when that is earlier (and enabled), so a long absence still
// shows everything that arrived meanwhile.

// newState is the saved record.
type newState struct {
	LastVisit int64            `json:"last_visit"` // unix seconds, 0 = never
	Formulae  map[string]int64 `json:"formulae"`   // name -> first seen, 0 = baseline
	Casks     map[string]int64 `json:"casks"`
}

// newTracker computes New flags and keeps the record up to date.
type newTracker struct {
	mu        sync.Mutex
	path      string // empty: new-packages.json in config.Dir()
	once      sync.Once
	prevVisit time.Time // the visit before this run; zero if none
	now       func() time.Time
}

var defaultNewTracker = &newTracker{now: time.Now}

func (t *newTracker) file() string {
	if t.path == "" {
		return filepath.Join(config.Dir(), "new-packages.json")
	}
	return t.path
}

func (t *newTracker) load() newState {
	var s newState
	if data, err := os.ReadFile(t.file()); err == nil { // #nosec G304 - bbrew's own file
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (t *newTracker) save(s newState) {
	data, err := json.Marshal(s)
	if err != nil {
		return
	}
	path := t.file()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

// newPackageNames returns the formulae and casks that are new, by the rules
// above, and records any names seen for the first time.
func (t *newTracker) newPackageNames(cacheDir string, cfg config.New) (formulae, casks map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	s := t.load()

	// The first call of the run takes the previous visit and records this one.
	t.once.Do(func() {
		if s.LastVisit > 0 {
			t.prevVisit = time.Unix(s.LastVisit, 0)
		}
		s.LastVisit = now.Unix()
	})

	cutoff := now.Add(-cfg.Window())
	if cfg.SinceLastVisit && !t.prevVisit.IsZero() && t.prevVisit.Before(cutoff) {
		cutoff = t.prevVisit
	}

	if cacheDir == "" {
		t.save(s)
		return map[string]bool{}, map[string]bool{}
	}
	api := filepath.Join(cacheDir, "api")
	track := func(kind string, seen map[string]int64) (map[string]int64, map[string]bool) {
		current := readNameSet(filepath.Join(api, kind+"_names.txt"))
		if current == nil { // no list to compare: keep the record as it is
			return seen, map[string]bool{}
		}
		before := readNameSet(filepath.Join(api, kind+"_names.before.txt"))
		firstRun := seen == nil
		next := make(map[string]int64, len(current))
		added := map[string]bool{}
		for name := range current {
			at, ok := seen[name]
			if !ok {
				// A new name, unless this is the first run, when only what
				// Homebrew itself reports as new counts.
				if !firstRun || (before != nil && !before[name]) {
					at = now.Unix()
				}
			}
			next[name] = at // names gone from the list are dropped
			if at > 0 && time.Unix(at, 0).After(cutoff) {
				added[name] = true
			}
		}
		return next, added
	}
	s.Formulae, formulae = track("formula", s.Formulae)
	s.Casks, casks = track("cask", s.Casks)
	t.save(s)
	return formulae, casks
}

// readNameSet reads one name per line, or returns nil if the file cannot be read.
func readNameSet(path string) map[string]bool {
	f, err := os.Open(path) // #nosec G304 - path is inside the Homebrew cache
	if err != nil {
		return nil
	}
	defer f.Close()
	names := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if name := strings.TrimSpace(sc.Text()); name != "" {
			names[name] = true
		}
	}
	return names
}

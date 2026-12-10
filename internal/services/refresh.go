package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"bbrew/internal/config"
)

// A refresh runs `brew update` and downloads the formula and cask lists and
// analytics again. How often it runs at start is the startup.refresh
// setting; af runs one on request. Installed state is read again at every
// start either way: it is local and catches changes made outside bbrew.

// refreshStampFile records when the last refresh succeeded (its mtime).
const refreshStampFile = "last-refresh"

// refreshPolicy is what startup.refresh works out to.
type refreshPolicy struct {
	off      bool          // only on request
	interval time.Duration // when not off; 0 means every start
	why      string        // where the interval comes from, for messages
}

// homebrewAutoUpdateSecs mirrors the HOMEBREW_AUTO_UPDATE_SECS default in
// Homebrew's Library/Homebrew/utils/auto-update.sh.
func homebrewAutoUpdateSecs(getenv func(string) string) (int, string) {
	if v := strings.TrimSpace(getenv("HOMEBREW_AUTO_UPDATE_SECS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n, "HOMEBREW_AUTO_UPDATE_SECS"
		}
	}
	switch {
	case getenv("HOMEBREW_NO_INSTALL_FROM_API") != "" || getenv("HOMEBREW_AUTO_UPDATE_TAP") != "":
		return 300, "Homebrew's default without the API"
	case getenv("HOMEBREW_DEV_CMD_RUN") != "":
		return 3600, "Homebrew's default after developer commands"
	}
	return 86400, "Homebrew's default"
}

// resolveRefresh works out the policy for a startup.refresh value.
func resolveRefresh(setting string, getenv func(string) string) refreshPolicy {
	switch setting {
	case config.RefreshOff:
		return refreshPolicy{off: true, why: "refresh is off"}
	case config.RefreshHomebrew:
		if getenv("HOMEBREW_NO_AUTO_UPDATE") != "" {
			return refreshPolicy{off: true, why: "HOMEBREW_NO_AUTO_UPDATE is set"}
		}
		secs, why := homebrewAutoUpdateSecs(getenv)
		return refreshPolicy{interval: time.Duration(secs) * time.Second, why: why}
	}
	hours, _ := strconv.Atoi(setting)
	return refreshPolicy{interval: time.Duration(hours) * time.Hour, why: "the refresh setting"}
}

// due reports whether a refresh should run, given when the last one did
// (zero: never).
func (p refreshPolicy) due(last, now time.Time) bool {
	if last.IsZero() {
		return true // nothing to show yet, or no record: refresh even when off
	}
	return !p.off && now.Sub(last) >= p.interval
}

// lastRefresh returns when the last refresh succeeded, or the zero time.
func lastRefresh() time.Time {
	if fi, err := os.Stat(filepath.Join(getCacheDir(), refreshStampFile)); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// markRefreshed records a successful refresh now.
func markRefreshed() {
	if ensureCacheDir() != nil {
		return
	}
	path := filepath.Join(getCacheDir(), refreshStampFile)
	_ = os.WriteFile(path, nil, 0o600)
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}

// ago describes a duration roughly: "5 min", "6h", "3 days".
func ago(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", max(int(d.Minutes()), 1))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// skippedMessage is the status line when a start skips the refresh.
func (p refreshPolicy) skippedMessage(last, now time.Time) string {
	msg := "Package lists from " + ago(now.Sub(last)) + " ago"
	if p.off {
		return msg + " (" + p.why + "; af refreshes)"
	}
	return fmt.Sprintf("%s; next refresh in %s (%s; af refreshes now)", msg, ago(p.interval-now.Sub(last)), p.why)
}

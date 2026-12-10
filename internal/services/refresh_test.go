package services

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrg/xdg"

	"bbrew/internal/config"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolveRefresh(t *testing.T) {
	tests := []struct {
		setting string
		env     map[string]string
		off     bool
		every   time.Duration
	}{
		{"homebrew", nil, false, 24 * time.Hour},
		{"homebrew", map[string]string{"HOMEBREW_AUTO_UPDATE_SECS": "600"}, false, 10 * time.Minute},
		{"homebrew", map[string]string{"HOMEBREW_NO_INSTALL_FROM_API": "1"}, false, 5 * time.Minute},
		{"homebrew", map[string]string{"HOMEBREW_DEV_CMD_RUN": "1"}, false, time.Hour},
		{"homebrew", map[string]string{"HOMEBREW_NO_AUTO_UPDATE": "1"}, true, 0},
		{"off", nil, true, 0},
		{"hours:6", map[string]string{"HOMEBREW_NO_AUTO_UPDATE": "1"}, false, 6 * time.Hour},
		{"hours:0", nil, false, 0},
	}
	for _, tt := range tests {
		st := config.Startup{Refresh: tt.setting}
		if mode, hours, ok := strings.Cut(tt.setting, ":"); ok {
			st.Refresh, st.RefreshHours = mode, map[string]int{"6": 6, "0": 0}[hours]
		}
		p := resolveRefresh(st, env(tt.env))
		if p.off != tt.off || (!p.off && p.interval != tt.every) {
			t.Errorf("%s %v: got off=%v every=%v", tt.setting, tt.env, p.off, p.interval)
		}
	}
}

func TestRefreshDue(t *testing.T) {
	now := time.Now()
	day := refreshPolicy{interval: 24 * time.Hour}
	if day.due(now.Add(-time.Hour), now) || !day.due(now.Add(-25*time.Hour), now) {
		t.Error("24h policy")
	}
	off := refreshPolicy{off: true}
	if off.due(now.Add(-1000*time.Hour), now) || !off.due(time.Time{}, now) {
		t.Error("off refreshes only when there was never a refresh")
	}
	if !(refreshPolicy{}).due(now, now) {
		t.Error("0 refreshes every start")
	}
}

func TestFetchAPIFileUsesETag(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	xdg.Reload() // CacheHome is read once; pick up the temporary one
	t.Cleanup(xdg.Reload)
	_ = ensureCacheDir()
	hits, full := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		full++
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write([]byte("[1]"))
	}))
	defer srv.Close()

	for range 2 {
		body, err := fetchAPIFile(srv.URL, "x.json")
		if err != nil || string(body) != "[1]" {
			t.Fatalf("body %q, %v", body, err)
		}
	}
	if hits != 2 || full != 1 {
		t.Errorf("hits %d, full downloads %d; want 2, 1", hits, full)
	}
	// Without the cached copy the ETag is not sent.
	_ = os.Remove(filepath.Join(getCacheDir(), "x.json"))
	if body, _ := fetchAPIFile(srv.URL, "x.json"); string(body) != "[1]" || full != 2 {
		t.Errorf("body %q after losing the cache, full %d", body, full)
	}
}

func TestRefreshSettingCarriesOldBrewUpdate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.toml")
	if err := os.WriteFile(path, []byte("[startup]\nbrew_update = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil || c.Startup.Refresh != config.RefreshOff {
		t.Fatalf("refresh = %q, %v", c.Startup.Refresh, err)
	}
	// An earlier form of the setting: refresh = "12" means every 12 hours.
	if err := os.WriteFile(path, []byte("[startup]\nrefresh = \"12\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.Startup.Refresh != config.RefreshEvery || c.Startup.RefreshHours != 12 {
		t.Errorf("numeric refresh: %q, %d", c.Startup.Refresh, c.Startup.RefreshHours)
	}
	if err := os.WriteFile(path, []byte("[startup]\nrefresh = \"homebrw\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.Startup.Refresh != config.RefreshHomebrew {
		t.Errorf("a typo falls back to the default: %q", c.Startup.Refresh)
	}
}

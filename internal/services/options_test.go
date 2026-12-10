package services

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"bbrew/internal/config"
	"bbrew/internal/models"
	"bbrew/internal/ui"
	"bbrew/internal/ui/components"
	"bbrew/internal/ui/theme"
)

// screenText returns the simulation screen as lines of text.
func screenText(screen tcell.SimulationScreen) string {
	cells, width, _ := screen.GetContents()
	var sb strings.Builder
	for i, c := range cells {
		if len(c.Runes) > 0 {
			sb.WriteRune(c.Runes[0])
		} else {
			sb.WriteRune(' ')
		}
		if (i+1)%width == 0 {
			sb.WriteRune('\n')
		}
	}
	return sb.String()
}

// readScreen reads the screen on the UI goroutine, after a draw.
func readScreen(app *tview.Application, screen tcell.SimulationScreen) string {
	var text string
	done := make(chan struct{})
	app.QueueUpdateDraw(func() {})
	app.QueueUpdate(func() { text = screenText(screen); close(done) })
	<-done
	return text
}

// waitFor polls the screen until it contains want.
func waitFor(t *testing.T, app *tview.Application, screen tcell.SimulationScreen, want string) string {
	t.Helper()
	return waitForWithin(t, app, screen, want, 3*time.Second)
}

// waitForWithin is waitFor with its own time limit, e.g. for a status
// message queued behind another (each stays components.MessageMinDuration).
func waitForWithin(t *testing.T, app *tview.Application, screen tcell.SimulationScreen, want string, limit time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(limit)
	for {
		text := readScreen(app, screen)
		if strings.Contains(text, want) || time.Now().After(deadline) {
			if !strings.Contains(text, want) {
				t.Fatalf("screen lacks %q:\n%s", want, text)
			}
			return text
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// newSimUI runs a minimal bbrew UI on a 120x40 simulation screen.
func newSimUI(t *testing.T) (*AppService, *InputService, tcell.SimulationScreen) {
	t.Helper()
	// Some keys save settings; keep them away from the real file.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	th := theme.NewTheme()
	s := &AppService{
		app: tview.NewApplication().SetScreen(screen), theme: th, layout: ui.NewLayout(th),
		packages: new([]models.Package), filteredPackages: new([]models.Package),
		brewfilePackages: new([]models.Package),
		vulnsService:     NewVulnsService(), diskUsage: NewDiskUsageService(),
		releaseAge: newTestReleaseAge(),
	}
	in := NewInputService(s, NewBrewService(), NewFlatpakService()).(*InputService)
	s.inputService = in
	s.layout.Setup()
	s.setupReleaseAge()
	s.app.SetInputCapture(in.HandleKeyEventInput).SetRoot(s.layout.Root(), true).
		SetFocus(s.layout.GetTable().View())
	s.app.SetBeforeDrawFunc(func(sc tcell.Screen) bool {
		w, h := sc.Size()
		s.layout.Resize(w, h)
		return false
	})
	stopped := make(chan struct{})
	go func() { _ = s.app.Run(); close(stopped) }()
	// Wait for the event loop to exit, so that work still queued by
	// background goroutines cannot draw while the next test sets up tview.
	t.Cleanup(func() { s.app.Stop(); <-stopped })
	waitFor(t, s.app, screen, "Help") // Run re-initialises the screen to 80x25
	screen.SetSize(120, 40)
	s.app.QueueUpdateDraw(func() {})

	return s, in, screen
}

func TestOptionsPanel(t *testing.T) {
	config.Set(config.Default())
	defer config.Set(config.Default())

	s, _, screen := newSimUI(t)
	key := func(k tcell.Key, r rune) { screen.InjectKey(k, r, tcell.ModNone) }

	key(tcell.KeyRune, 'o')
	text := waitFor(t, s.app, screen, "Ctrl+S save, Esc cancel")
	for _, want := range []string{"View", "Startup", "▸ Start sort", "‹ name ›", "Alphabetical.", "Save"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}

	// j moves and the description follows; l changes the value and its
	// description.
	key(tcell.KeyRune, 'j')
	waitFor(t, s.app, screen, "Filter at start")
	key(tcell.KeyRune, 'j')
	key(tcell.KeyRune, 'l')
	waitFor(t, s.app, screen, "Formulae only.")
	key(tcell.KeyRune, 'h')

	// Borders, past Remember filter: Ctrl+N, Q is not quit, Space switches
	// it off.
	key(tcell.KeyCtrlN, 0)
	waitFor(t, s.app, screen, "▸ Remember filter")
	key(tcell.KeyCtrlN, 0)
	waitFor(t, s.app, screen, "▸ Hide other OS packages")
	key(tcell.KeyCtrlN, 0)
	waitFor(t, s.app, screen, "▸ Borders")
	key(tcell.KeyRune, 'Q')
	key(tcell.KeyRune, ' ')
	waitFor(t, s.app, screen, "‹ no ›")
	key(tcell.KeyCtrlS, 0)
	waitFor(t, s.app, screen, "Settings saved to")
	if config.Get().View.Borders {
		t.Error("borders still on in the settings in effect")
	}
	saved, err := config.Load(config.Path())
	if err != nil || saved.View.Borders || saved.View.Filter != "none" {
		t.Errorf("saved file: %+v, %v", saved.View, err)
	}
	if _, err := os.Stat(config.Path()); err != nil {
		t.Error(err)
	}

	// Edit the export path: G jumps to the end, k up to it (past the vulns
	// and new packages items), Enter edits,
	// j types, Enter keeps; then Esc cancels the panel without saving.
	key(tcell.KeyRune, 'o')
	waitFor(t, s.app, screen, "Ctrl+S save, Esc cancel")
	key(tcell.KeyRune, 'G')
	for range 3 {
		key(tcell.KeyRune, 'k')
	}
	waitFor(t, s.app, screen, "▸ Export Brewfile to")
	key(tcell.KeyEnter, 0)
	key(tcell.KeyRune, 'j')
	key(tcell.KeyEnter, 0)
	waitFor(t, s.app, screen, "~/Brewfilej")
	key(tcell.KeyEsc, 0)
	deadline := time.Now().Add(2 * time.Second)
	for strings.Contains(readScreen(s.app, screen), "Ctrl+S save, Esc cancel") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if strings.Contains(readScreen(s.app, screen), "Ctrl+S save, Esc cancel") {
		t.Error("Esc did not close the panel")
	}
	if config.Get().Actions.ExportPath != "~/Brewfile" {
		t.Error("Esc saved the edited path")
	}
}

func TestConfirmRecentRelease(t *testing.T) {
	config.Set(config.Default())
	defer config.Set(config.Default())
	s, in, screen := newSimUI(t)

	recent := models.NewPackageFromFormula(testFormula("jq", "1.8.1", 0, 0))
	old := models.NewPackageFromFormula(testFormula("wget", "1.25.0", 0, 0))
	s.releaseAge.entries[releaseKey(recent)] = releaseEntry{Time: time.Now().Add(-3 * time.Hour), Source: "bottle", V: releaseLookupVersion}
	s.releaseAge.entries[releaseKey(old)] = releaseEntry{Time: time.Now().Add(-30 * 24 * time.Hour), Source: "bottle", V: releaseLookupVersion}

	ran := make(chan string, 2)
	s.app.QueueUpdateDraw(func() {
		in.confirmRelease(recent, "plain question", "Update anyway?", func() { ran <- "recent" })
	})
	text := waitFor(t, s.app, screen, "Update anyway?")
	if !strings.Contains(text, "Released in the last 24h") || !strings.Contains(text, "jq 1.8.1, 3h ago") {
		t.Errorf("warning text:\n%s", text)
	}

	// With confirmations off, an old release runs at once; a recent one
	// still asks.
	c := config.Default()
	c.Actions.Confirm = false
	config.Set(c)
	s.app.QueueUpdateDraw(func() {
		in.closeModal()
		in.confirmRelease(old, "plain question", "Update anyway?", func() { ran <- "old" })
	})
	select {
	case got := <-ran:
		if got != "old" {
			t.Errorf("ran %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("old release did not run without confirmation")
	}
	s.app.QueueUpdateDraw(func() {
		in.confirmRelease(recent, "plain question", "Update anyway?", func() { ran <- "recent" })
	})
	waitFor(t, s.app, screen, "Update anyway?")
	select {
	case got := <-ran:
		t.Errorf("%s ran without confirmation", got)
	default:
	}
}

func TestBordersAndFilterRemembered(t *testing.T) {
	config.Set(config.Default())
	defer config.Set(config.Default())
	s, _, screen := newSimUI(t)
	key := func(k tcell.Key, r rune) { screen.InjectKey(k, r, tcell.ModNone) }
	saved := func() config.Config {
		t.Helper()
		c, err := config.Load(config.Path())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	// b saves the borders choice.
	key(tcell.KeyRune, 'b')
	for i := 0; ; i++ {
		if _, err := os.Stat(config.Path()); err == nil {
			break
		}
		if i == 300 {
			t.Fatal("settings file not written")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if saved().View.Borders || config.Get().View.Borders {
		t.Error("borders not saved as off")
	}

	// The filter is saved only with remember_filter on.
	key(tcell.KeyRune, 'f')
	waitFor(t, s.app, screen, "Filter (Esc to close)")
	key(tcell.KeyRune, 'o')
	waitFor(t, s.app, screen, "Search (Outdated)")
	if got := saved().View.Filter; got != "none" {
		t.Errorf("filter saved as %q with remember_filter off", got)
	}
	c := config.Get()
	c.View.RememberFilter = true
	config.Set(c)
	key(tcell.KeyRune, 'c')
	waitFor(t, s.app, screen, "Search (Outdated+Casks)")
	if got := saved().View; got.Filter != "outdated" || got.Kind != "casks" {
		t.Errorf("saved filter %q kind %q, want outdated casks", got.Filter, got.Kind)
	}
}

// Every description, for every value it can show, fits in full when the
// options panel is at its widest; narrower screens may still cut it.
func TestOptionDescriptionsFit(t *testing.T) {
	def := config.Default()
	for _, f := range optionFields() {
		if f.item.Describe == nil {
			continue
		}
		values := f.item.Choices
		if len(values) == 0 {
			values = []string{f.get(def)}
		}
		for _, v := range values {
			if d := f.item.Describe(v); !components.OptionDescriptionFits(d) {
				t.Errorf("%s = %q: description too long (%d chars): %s", f.item.Label, v, len(d), d)
			}
		}
	}
}

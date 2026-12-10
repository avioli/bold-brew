package services

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"bbrew/internal/config"
	"bbrew/internal/models"
	"bbrew/internal/ui"
	"bbrew/internal/ui/theme"
)

var (
	AppName    = "Bold Brew"
	AppVersion = "0.0.1"
)

type AppServiceInterface interface {
	GetApp() *tview.Application
	GetLayout() ui.LayoutInterface
	Boot() (err error)
	BuildApp()
	SetBrewfilePath(path string)
	IsBrewfileMode() bool
	GetBrewfilePackages() *[]models.Package
	// SetStartupWarning shows msg in the status line when the TUI starts.
	SetStartupWarning(msg string)
	// ExitLog is output to print after the TUI exits (the log of a command
	// stopped by quitting), or "".
	ExitLog() string
}

// AppService manages the application state, Homebrew integration, and UI components.
type AppService struct {
	app    *tview.Application
	theme  *theme.Theme
	layout ui.LayoutInterface

	mu               sync.RWMutex // Protects packages, filteredPackages, brewfilePackages, activeFilter
	refreshing       atomic.Bool  // a refreshAll is running
	activity         *activity    // background work, shown in the status bar
	diskScanGen      atomic.Int64 // the latest full disk scan, for its activity label
	rescanAll        atomic.Bool  // the next refreshResults measures all disk usage
	packages         *[]models.Package
	filteredPackages *[]models.Package
	activeFilter     PackageFilter
	availableTotal   int             // packages search starts from, for the counter
	relation         *relationFilter // dependency/dependent filter, overrides activeFilter
	deps             *depIndex       // built lazily from packages
	depsMu           sync.Mutex      // protects deps (not mu: callers may hold mu)
	activeSort       models.SortMode
	selection        selection // packages marked for batch actions
	brewVersion      string

	// Brewfile support
	brewfilePath     string
	brewfilePackages *[]models.Package
	brewfileTaps     []string // Taps required by the Brewfile

	brewService       BrewServiceInterface
	flatpakService    FlatpakServiceInterface
	masService        MasServiceInterface
	vulnsService      VulnsServiceInterface
	diskUsage         *DiskUsageService
	releaseAge        *ReleaseAgeService
	releaseTimer      *time.Timer           // see scheduleSelectedRelease
	dataProvider      DataProviderInterface // Direct access for Brewfile operations
	selfUpdateService SelfUpdateServiceInterface
	inputService      InputServiceInterface

	exitLog        string // see ExitLog
	startupWarning string // see SetStartupWarning
	noColor        bool   // NO_COLOR is set
}

// NewAppService creates a new instance of AppService with initialized components.
var NewAppService = func() AppServiceInterface {
	app := tview.NewApplication().
		EnableMouse(true). // Capture mouse events directly to prevent middle-click paste from injecting key actions
		EnablePaste(true)  // Use bracketed paste mode so pasted text is handled as a single event
	// Honour NO_COLOR (tcell does not): draw through a colour-stripping screen.
	if theme.NoColor() {
		if screen, err := tcell.NewScreen(); err == nil {
			app.SetScreen(theme.NoColorScreen{Screen: screen})
		}
	}
	themeService := theme.NewTheme()
	layout := ui.NewLayout(themeService)

	s := &AppService{
		noColor: theme.NoColor(),
		app:     app,
		theme:   themeService,
		layout:  layout,

		packages:         new([]models.Package),
		filteredPackages: new([]models.Package),
		brewVersion:      "-",

		brewfilePath:     "",
		brewfilePackages: new([]models.Package),
		activity:         newActivity(),
	}

	// Initialize services
	s.dataProvider = NewDataProvider()
	s.brewService = NewBrewService()
	s.flatpakService = NewFlatpakService()
	s.masService = NewMasService()
	s.vulnsService = NewVulnsService()
	s.diskUsage = NewDiskUsageService()
	s.releaseAge = NewReleaseAgeService()
	s.inputService = NewInputService(s, s.brewService, s.flatpakService)
	s.selfUpdateService = NewSelfUpdateService()

	return s
}

func (s *AppService) GetApp() *tview.Application    { return s.app }
func (s *AppService) GetLayout() ui.LayoutInterface { return s.layout }

// SetBrewfilePath enables Brewfile mode, which starts in Brewfile order.
func (s *AppService) SetBrewfilePath(path string) {
	s.brewfilePath = path
	if path != "" {
		s.activeSort = models.SortBrewfile
	}
}

func (s *AppService) ExitLog() string              { return s.exitLog }
func (s *AppService) SetStartupWarning(msg string) { s.startupWarning = msg }
func (s *AppService) IsBrewfileMode() bool         { return s.brewfilePath != "" }

// outputWriter returns a thread-safe writer that streams to the output panel.
func (s *AppService) outputWriter() *ui.ThreadSafeWriter {
	return ui.NewThreadSafeWriter(s.app, s.layout.GetOutput().View())
}

func (s *AppService) GetBrewfilePackages() *[]models.Package {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.brewfilePackages
}

// Boot initializes the application by setting up Homebrew and loading formulae data.
func (s *AppService) Boot() (err error) {
	if s.brewVersion, err = s.brewService.GetBrewVersion(); err != nil {
		// This error is critical, as we need Homebrew to function
		return fmt.Errorf("failed to get Homebrew version: %v", err)
	}

	// Load Homebrew data from cache, however old, for a fast startup; the
	// refresh after `brew update` (or straight away) fetches it all again.
	if err = s.dataProvider.SetupData(FromCache); err != nil {
		// Log error but don't fail - app can work with empty/partial data
		fmt.Fprintf(os.Stderr, "Warning: failed to load Homebrew data (will retry in background): %v\n", err)
	}

	// Initialize packages and filteredPackages
	s.packages = s.dataProvider.GetPackages()
	*s.filteredPackages = *s.packages

	// If Brewfile is specified, parse it and filter packages
	if s.IsBrewfileMode() {
		if err = s.loadBrewfilePackages(); err != nil {
			return fmt.Errorf("failed to load Brewfile: %v", err)
		}
	}

	return nil
}

// refreshAll runs a refresh: `brew update`, then the package lists and
// installed state again, and records it when it worked. Only one runs at a
// time; it returns false when one was already running. rescanAll measures
// all disk usage afterwards, not only what changed.
func (s *AppService) refreshAll(rescanAll bool) bool {
	if !s.refreshing.CompareAndSwap(false, true) {
		return false
	}
	defer s.refreshing.Store(false)
	s.app.QueueUpdateDraw(func() {
		s.layout.GetNotifier().ShowWarning("Updating Homebrew formulae...")
	})
	s.activity.set("update", "brew update")
	updateErr := s.brewService.UpdateHomebrew()
	s.activity.done("update")
	// Reload even if brew update failed: the lists come from formulae.brew.sh.
	if rescanAll {
		s.rescanAll.Store(true)
	}
	err := s.refreshResults(FreshAll)
	s.app.QueueUpdateDraw(func() {
		n := s.layout.GetNotifier()
		switch {
		case err != nil:
			n.ShowError("Could not download the package lists: " + err.Error())
		case updateErr != nil:
			n.ShowError("Could not update Homebrew formulae; package lists downloaded")
		default:
			n.ShowSuccess("Homebrew formulae updated successfully")
		}
	})
	if err == nil && updateErr == nil {
		markRefreshed()
	}
	return true
}

// BuildApp builds the application layout, sets up event handlers, and initializes the UI components.
func (s *AppService) BuildApp() {
	cfg := config.Get()

	// Build the layout
	s.layout.Setup()
	s.layout.ApplyPrefs(cfg.View.Borders, cfg.View.Details, cfg.View.Log, cfg.View.LogHeight)
	if !s.IsBrewfileMode() {
		s.activeSort = sortModeFromConfig(cfg.View.Sort)
	}
	s.activeFilter = filterFromConfig(cfg.View.Filter, cfg.View.Kind)

	// Enable Brewfile mode features if needed
	if s.IsBrewfileMode() {
		s.layout.GetSearch().Field().SetLabel("Search (Brewfile): ")
		s.inputService.EnableBrewfileMode() // Add Install All action
	}

	// Status messages are queued; let the notifier redraw from its timer.
	s.layout.GetNotifier().SetScheduler(func(f func()) { s.app.QueueUpdateDraw(f) })
	s.layout.GetNotifier().ShowInfo("Using " + firstLine(s.brewVersion))
	if s.startupWarning != "" {
		s.layout.GetNotifier().ShowError(s.startupWarning)
	}

	// Adapt the layout to the screen width before every draw.
	s.app.SetBeforeDrawFunc(func(screen tcell.Screen) bool {
		width, height := screen.Size()
		s.layout.Resize(width, height)
		return false
	})

	// Evaluate if there is a new version available
	// This is done in a goroutine to avoid blocking the UI during startup
	go func() {
		if !cfg.Startup.CheckBbrewUpdate {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		s.activity.set("bbrew", "version check")
		latestVersion, err := s.selfUpdateService.CheckForUpdates(ctx)
		s.activity.done("bbrew")
		if err != nil || latestVersion == AppVersion {
			return
		}
		s.app.QueueUpdateDraw(func() {
			s.layout.GetNotifier().ShowWarning(fmt.Sprintf("%s %s: new version available: %s", AppName, AppVersion, latestVersion))
		})
	}()

	// Anything written to the Log (commands, batch progress) shows it if it
	// was hidden. The changed func runs on its own goroutine.
	s.layout.GetOutput().View().SetChangedFunc(func() {
		s.app.QueueUpdateDraw(func() {
			if s.layout.GetOutput().View().GetText(false) != "" {
				s.layout.ShowLog()
			}
		})
	})

	// "Disk Usage" in the details panel comes from the background scan.
	s.layout.GetDetails().SetDiskUsageFunc(func(pkg *models.Package) (*models.DiskUsage, bool) {
		_, scanned := s.diskUsage.Totals()
		return s.diskUsage.Get(pkg.Type, pkg.Name), scanned
	})

	s.setupReleaseAge()

	// "Required by" in the details panel comes from the dependency index.
	s.layout.GetDetails().SetRequiredByFunc(func(name string) []string {
		return s.dependencyIndex().installedDependents(name)
	})

	// Table handler to update the details view when a table row is selected
	tableSelectionChangedFunc := func(row, _ int) {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if row > 0 && row-1 < len(*s.filteredPackages) {
			pkg := &(*s.filteredPackages)[row-1]
			vulns, _ := s.vulnsService.GetCachedVulns(pkg.Name)
			s.layout.GetDetails().SetContent(pkg, vulns)
			s.scheduleSelectedRelease(*pkg)
		}
	}
	s.layout.GetTable().View().SetSelectionChangedFunc(tableSelectionChangedFunc)

	// Search input handlers
	inputDoneFunc := func(key tcell.Key) {
		if key == tcell.KeyEnter || key == tcell.KeyEscape {
			s.app.SetFocus(s.layout.GetTable().View()) // Set focus back to the table on Enter or Escape
		}
	}
	changedFunc := func(text string) { // Each time the search input changes
		s.search(text, true) // Perform search and scroll to top
	}
	s.layout.GetSearch().SetHandlers(inputDoneFunc, changedFunc)

	// Add key event handler
	s.app.SetInputCapture(s.inputService.HandleKeyEventInput)

	// Set the root of the application to the layout's root and focus on the table view
	s.app.SetRoot(s.layout.Root(), true)
	s.app.SetFocus(s.layout.GetTable().View())
	// Background work in the status bar. Drawn from a goroutine, as work
	// may start on the UI goroutine; the draw reads the latest text.
	s.activity.show = func() {
		go s.app.QueueUpdateDraw(func() { s.layout.SetActivity(s.activity.text()) })
	}

	// Start background tasks: install taps first (if Brewfile mode), then update Homebrew
	go func() {
		// In Brewfile mode, install missing taps first
		if s.IsBrewfileMode() && len(s.brewfileTaps) > 0 {
			s.installBrewfileTapsAtStartup()
		}
		// Then refresh everything when it is due (startup.refresh), or else
		// read installed state again, which is local and quick.
		policy := resolveRefresh(cfg.Startup, os.Getenv)
		last, now := lastRefresh(), time.Now()
		if policy.due(last, now) {
			s.refreshAll(false) // the scan at start measures everything already
			return
		}
		s.forceRefreshResults()
		s.app.QueueUpdateDraw(func() {
			s.layout.GetNotifier().ShowInfo(policy.skippedMessage(last, now))
		})
	}()

	// Measure disk usage from the cached data right away; the refresh
	// after `brew update` measures again.
	s.startDiskScan()
	go s.watchDownloads()

	// Initial results: all (or Brewfile) packages, through the start filter.
	s.inputService.RefreshFilterLabel()
	s.search("", true)
	s.requestReleaseDates()
}

// sortModeFromConfig maps the view.sort setting to a sort mode.
func sortModeFromConfig(name string) models.SortMode {
	switch name {
	case "downloads":
		return models.SortByDownloads
	case "rank":
		return models.SortByRank
	case "size":
		return models.SortBySize
	}
	return models.SortByName
}

// filterFromConfig maps the view.filter (e.g. "outdated+leaves") and view.kind settings to a filter.
func filterFromConfig(status, kind string) PackageFilter {
	f := PackageFilter{Status: parseStatus(status)}
	switch kind {
	case "formulae":
		f.Kind = KindFormulae
	case "casks":
		f.Kind = KindCasks
	}
	return f
}

// firstLine returns the first line of s.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

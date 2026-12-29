package launcher

import (
	"math"
	"runtime"
	"testing"
	"time"
	"weak"

	"wox/common"
	"wox/ui/launcher/component"
	"wox/ui/launcher/decoration"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

// Falling snow keeps animating after the ice stops growing. Only changes to the
// launcher-side image should damage the launcher, including clearing its old area.
func TestHolidayDecorationEdgeDamage(t *testing.T) {
	var damage []ui.Rect
	s := holidayDecorationWindow{invalidateEdge: func(r ui.Rect) error { damage = append(damage, r); return nil }}
	edge := decoration.LauncherEdge{Image: &ui.Image{}, Size: ui.Size{Width: 750, Height: 12}}
	s.setLauncherEdge(edge)
	s.setLauncherEdge(edge)
	edge.Size = ui.Size{Width: 625, Height: 26}
	s.setLauncherEdge(edge)
	s.setLauncherEdge(decoration.LauncherEdge{})
	s.setLauncherEdge(decoration.LauncherEdge{})
	if len(damage) != 3 || damage[0] != (ui.Rect{Width: 750, Height: 12}) ||
		damage[1] != (ui.Rect{Width: 750, Height: 26}) || damage[2] != (ui.Rect{Width: 625, Height: 26}) {
		t.Fatalf("launcher edge damage = %+v", damage)
	}
}

// Settings describes the eligible occurrence even when its launcher is hidden.
func TestHolidayDecorationDescription(t *testing.T) {
	app := bindTestApp(&App{
		isPrimary: true,
		language: languageCatalog{translations: map[string]string{
			"ui_holiday_decorations_tips":       "Seasonal decorations",
			"ui_holiday_decoration_active":      "%s (%s to %s)",
			"ui_holiday_decoration_winter_snow": "Snowfall",
			"ui_holiday_decoration_new_year":    "New Year Fireworks",
		}}})
	december := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.Local)
	newYear := time.Date(2027, time.January, 1, 12, 0, 0, 0, time.Local)
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
	if got := app.holidayDecorationDescription(december); got != "Seasonal decorations\nSnowfall (2026-12-01 to 2026-12-25)" {
		t.Fatalf("active description = %q", got)
	}
	if got := app.holidayDecorationDescription(newYear); got != "Seasonal decorations\nNew Year Fireworks (2026-12-30 to 2027-01-03)" {
		t.Fatalf("new year description = %q", got)
	}
	if got := app.holidayDecorationDescription(december.AddDate(0, 1, 0)); got != "Seasonal decorations" {
		t.Fatalf("out-of-season description = %q", got)
	}
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: false})
	if got := app.holidayDecorationDescription(december); got != "Seasonal decorations" {
		t.Fatalf("disabled description = %q", got)
	}
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
	app.appearance.palette.Surfaces = component.LoadThemeSurfaces(common.ThemeSurfaces{"App": {Frame: &common.ThemeSurfaceImage{Source: "frame.png"}}}, nil)
	if got := app.holidayDecorationDescription(december); got != "Seasonal decorations" {
		t.Fatalf("image theme description = %q", got)
	}
	app.appearance.palette.Surfaces = rainMotion(t, true).source
	if app.holidayDecorationsEnabled() || !app.generalSettings.Data().HolidayDecorations {
		t.Fatal("a static WoxView theme must suppress holidays without changing preferences")
	}
	app.appearance.palette.Surfaces = nil
	if !app.holidayDecorationsEnabled() {
		t.Fatal("holiday preference was not restored")
	}
}

// Only the live theme accessory can hand a primary press to the launcher.
func TestThemeOuterWindowDrag(t *testing.T) {
	s := holidayDecorationWindow{active: true}
	drags := 0
	start := func() { drags++ }
	if s.outerPointer(start) != nil {
		t.Fatal("seasonal decorations must remain click-through")
	}

	s.motion = &themeMotion{outer: &common.ThemeOuterDecoration{}}
	if s.outerPointer(start) != nil {
		t.Fatal("exterior must default to click-through")
	}
	s.motion.outer.Draggable = true
	pointer := s.outerPointer(start)
	press := ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary}
	for _, event := range []ui.PointerEvent{
		{Kind: ui.PointerDown, Button: ui.PointerButtonSecondary},
		{Kind: ui.PointerDown, Button: ui.PointerButtonMiddle},
		{Kind: ui.PointerMove}, {Kind: ui.PointerScroll},
		{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary},
	} {
		pointer(event)
	}
	if drags != 0 {
		t.Fatalf("unexpected drags without a primary press: %d", drags)
	}
	pointer(press)
	if drags != 1 {
		t.Fatalf("primary press started %d drags, want 1", drags)
	}
	s.active = false
	pointer(press)
	s.active, s.motion = true, &themeMotion{}
	pointer(press)
	if drags != 1 {
		t.Fatal("hidden or replaced decoration started a drag")
	}
}

func TestThemeOuterPointerDoesNotPinMotion(t *testing.T) {
	motion := &themeMotion{outer: &common.ThemeOuterDecoration{Draggable: true}}
	weakMotion := weak.Make(motion)
	s := holidayDecorationWindow{active: true, motion: motion}
	pointer := s.outerPointer(func() {})
	s.motion = nil
	motion = nil
	runtime.GC()
	runtime.GC()
	if weakMotion.Value() != nil {
		t.Fatal("outerPointer callback pinned replaced themeMotion")
	}
	pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary})
}

// TestHolidayDecorationDragPlacement keeps native motion and explicit positioning
// mutually exclusive while preserving resize, clipping and monitor updates.
func TestHolidayDecorationDragPlacement(t *testing.T) {
	first := screen.Display{ID: "external", Scale: 1.25}
	second := screen.Display{ID: "internal", Scale: 2}
	start := ui.Rect{X: -800, Y: 150, Width: 750, Height: 90}
	s := holidayDecorationWindow{bounds: start, ownerHeight: 75, display: first, followsParent: true}
	moved := start
	moved.X, moved.Y = 100, 80
	if s.needsPlacement(moved, 75, second) {
		t.Fatal("a desktop translation must not reposition a natively attached window")
	}
	clipped := moved
	clipped.Height = 30
	overlapped := start
	overlapped.Height = 91
	wider := moved
	wider.Width = 900
	if !s.needsPlacement(clipped, 75, second) || !s.needsPlacement(overlapped, 75, second) || !s.needsPlacement(wider, 75, second) || !s.needsPlacement(moved, 120, second) {
		t.Fatal("resizing the launcher or clipping the sky must re-anchor the window")
	}
	s.followsParent = false
	if !s.needsPlacement(moved, 75, first) || !s.needsPlacement(start, 75, second) || s.needsPlacement(start, 75, first) {
		t.Fatal("independent windows must follow changes to absolute bounds or display")
	}
}

// TestHolidayDecorationBounds follows the same owner across logical desktops, including
// a negative-origin monitor, a display with only a sliver of sky left, and macOS rim overlap.
func TestHolidayDecorationBounds(t *testing.T) {
	cases := []struct {
		owner                    ui.Rect
		work                     screen.Rect
		density, overlap, height float32
		wantOverlap              float32
	}{
		{ui.Rect{X: 240, Y: 300, Width: 750, Height: 75}, screen.Rect{Y: 32, Width: 1600, Height: 900}, 1, 0, 90, 0},
		{ui.Rect{X: 240, Y: 300, Width: 750, Height: 75}, screen.Rect{Y: 32, Width: 1600, Height: 900}, 1, 1, 90, 1},
		{ui.Rect{X: -1500, Y: -205, Width: 750, Height: 75}, screen.Rect{X: -1920, Y: -240, Width: 1920, Height: 1080}, 1.2, 1, 35, 1},
		{ui.Rect{X: -1500, Y: -241, Width: 750, Height: 75}, screen.Rect{X: -1920, Y: -240, Width: 1920, Height: 1080}, 1, 1, 0, 0},
		{ui.Rect{X: 400, Y: 300, Width: 900, Height: 75}, screen.Rect{Width: 2000, Height: 1080}, 1.2, 0, 108, 0},
	}
	for _, c := range cases {
		b := decorationBounds(c.owner, c.work, 90*c.density, c.overlap)
		if b.X != c.owner.X || b.Width != c.owner.Width ||
			math.Abs(float64(b.Y-(c.owner.Y-c.height))) > .001 ||
			math.Abs(float64((b.Y+b.Height)-(c.owner.Y+c.wantOverlap))) > .001 {
			t.Errorf("owner %+v, work area %+v, overlap %g: got snow bounds %+v", c.owner, c.work, c.overlap, b)
		}
	}
}

// TestScheduleHolidayDecorationOnShowDefersAndCancels verifies that launcher wake
// defers decoration work off the show turn and drops stale callbacks after hide or close.
func TestScheduleHolidayDecorationOnShowDefersAndCancels(t *testing.T) {
	december := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.Local)
	january := time.Date(2026, time.January, 8, 12, 0, 0, 0, time.Local)

	t.Run("defers in-season show until timer posts to UI", func(t *testing.T) {
		posted := make(chan func(), 1)
		app := bindTestApp(&App{
			isPrimary: true,
			visible:   true,
			uiPost: func(fn func()) error {
				posted <- fn
				return nil
			},
		})
		t.Cleanup(func() {
			app.stopDecorationTimer()
			app.decoration.close()
		})
		app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
		// Settings open lets syncHolidayDecoration arm decorationTimer without needing native windows.
		app.settingsWindow.open = true

		app.scheduleHolidayDecorationOnShowAt(december, 5*time.Millisecond)
		if app.decoration.showTimer == nil {
			t.Fatal("expected deferred show timer during active holiday period")
		}
		if app.decorationTimer != nil {
			t.Fatal("syncHolidayDecoration ran synchronously during launcher show")
		}

		select {
		case fn := <-posted:
			fn()
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for deferred holiday decoration post")
		}
		if app.decoration.showTimer != nil {
			t.Fatal("showTimer remained set after deferred callback ran")
		}
		if app.decorationTimer == nil {
			t.Fatal("deferred callback did not invoke syncHolidayDecoration")
		}
	})

	t.Run("hide cancels pending show and ignores stale posted callback", func(t *testing.T) {
		posted := make(chan func(), 1)
		app := bindTestApp(&App{
			isPrimary: true,
			visible:   true,
			uiPost: func(fn func()) error {
				posted <- fn
				return nil
			},
		})
		t.Cleanup(func() {
			app.stopDecorationTimer()
			app.decoration.close()
		})
		app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
		app.settingsWindow.open = true

		app.scheduleHolidayDecorationOnShowAt(december, 5*time.Millisecond)
		var stale func()
		select {
		case stale = <-posted:
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for deferred holiday decoration post")
		}

		// Simulate launcher hiding before the UI thread drains the posted callback.
		app.settingsWindow.open = false
		app.setLauncherVisible(false)
		app.settingsWindow.open = true
		stale()

		if app.decorationTimer != nil {
			t.Fatal("stale deferred show callback ran syncHolidayDecoration after hide")
		}
	})

	t.Run("skips deferral when disabled, out of season, or already active", func(t *testing.T) {
		app := bindTestApp(&App{isPrimary: true, visible: true})
		t.Cleanup(func() {
			app.stopDecorationTimer()
			app.decoration.close()
		})

		app.generalSettings.ApplyData(settingsData{HolidayDecorations: false})
		app.scheduleHolidayDecorationOnShowAt(december, time.Hour)
		if app.decoration.showTimer != nil {
			t.Fatal("disabled holiday decorations should not arm a deferred show timer")
		}

		app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
		app.scheduleHolidayDecorationOnShowAt(january, time.Hour)
		if app.decoration.showTimer != nil {
			t.Fatal("out-of-season show should not arm a deferred show timer")
		}

		app.decoration.active = true
		app.scheduleHolidayDecorationOnShowAt(december, time.Hour)
		if app.decoration.showTimer != nil {
			t.Fatal("already-active holiday decoration should sync directly without arming a timer")
		}
	})

	t.Run("bounds placement and close respect pending deferred show", func(t *testing.T) {
		postedCount := 0
		app := bindTestApp(&App{
			isPrimary: true,
			visible:   true,
			uiPost: func(fn func()) error {
				postedCount++
				return nil
			},
		})
		app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
		app.scheduleHolidayDecorationOnShowAt(december, time.Hour)
		if app.decoration.showTimer == nil {
			t.Fatal("expected deferred show timer")
		}

		// Bounds updates before the deferred show runs must not wake syncHolidayDecoration early.
		app.decoration.window = &ui.ManagedWindow{}
		app.scheduleDecorationPlacement()
		if app.decoration.placementPending || postedCount != 0 {
			t.Fatalf("placement bypassed deferred show: placementPending=%t postedCount=%d", app.decoration.placementPending, postedCount)
		}

		// Close must stop the timer even if the accessory window was never opened.
		app.decoration.window = nil
		app.decoration.close()
		if app.decoration.showTimer != nil {
			t.Fatal("close did not cancel pending show timer when window was nil")
		}
	})
}

func TestHolidayDecorationElapsedContinuesWhileHidden(t *testing.T) {
	started := time.Now().Add(-90 * time.Second)
	s := holidayDecorationWindow{active: true, started: started}
	s.hide()
	if s.active {
		t.Fatal("expected hide to mark decoration inactive")
	}
	if !s.started.Equal(started) {
		t.Fatalf("expected started timestamp to remain %v across hide, got %v", started, s.started)
	}
	s.close()
	if !s.started.IsZero() {
		t.Fatalf("expected close to reset started timestamp, got %v", s.started)
	}
}

type holidayFrameRecorder struct {
	frame    decoration.Frame
	released bool
}

func (r *holidayFrameRecorder) ReleaseImages() { r.released = true }

// A resumed launcher must not lose the edge texture to a stale trim callback.
func TestHolidayDecorationIdleImageTrim(t *testing.T) {
	app := bindTestApp(&App{})
	recorder := &holidayFrameRecorder{}
	s := &app.decoration
	s.started = time.Now()
	s.edge = decoration.LauncherEdge{Image: &ui.Image{}}
	s.effect = recorder
	app.visible = true
	app.trimIdleImageCache()
	if recorder.released || s.edge.Image == nil {
		t.Fatal("visible decoration was trimmed")
	}
	app.visible = false
	app.trimIdleImageCache()
	if !recorder.released || s.edge != (decoration.LauncherEdge{}) || s.started.IsZero() || s.effect != recorder {
		t.Fatal("idle trim must drop both image owners and preserve the effect timeline")
	}
}

func (r *holidayFrameRecorder) Draw(_ *ui.DisplayList, frame decoration.Frame) decoration.FrameResult {
	r.frame = frame
	return decoration.FrameResult{}
}

// Repositioning the accessory can pause its clock, but only opening the launcher can arm a fall.
func TestHolidayDecorationVisibleFrameClock(t *testing.T) {
	recorder := &holidayFrameRecorder{}
	app := bindTestApp(&App{})
	s := &app.decoration
	s.window, s.effect, s.active = &ui.ManagedWindow{}, recorder, true
	s.started, s.ownerHeight = time.Now().Add(-24*time.Hour), 240
	app.setLauncherVisible(true)
	draw := func() { s.draw(&ui.DisplayList{}, ui.FrameInfo{}) }
	draw()
	if !recorder.frame.JustOpened || recorder.frame.VisibleDelta != 0 || recorder.frame.Elapsed < 24*time.Hour || recorder.frame.LauncherHeight != 240 {
		t.Fatalf("incorrect first visible frame: %+v", recorder.frame)
	}
	app.setLauncherVisible(true)
	draw()
	if recorder.frame.JustOpened {
		t.Fatal("a repeated show while visible rearmed the decoration")
	}
	s.hide()
	s.active = true
	draw()
	if recorder.frame.JustOpened || recorder.frame.VisibleDelta != 0 {
		t.Fatal("restoring decoration placement must resume with no elapsed animation time")
	}
	app.querySession.query.QueryText = "wox"
	s.isQueryActive = app.holidayDecorationQueryActive
	draw()
	if !recorder.frame.QueryActive {
		t.Fatal("expected QueryActive=true when query text is non-empty")
	}
	app.querySession.query.QueryText = ""
	app.appearance.palette.AppContentBackground = ui.Color{}
	app.appearance.palette.background = ui.Color{R: 255, G: 255, B: 255, A: 255}
	s.isDarkTheme = func() bool { return app.appearance.palette.isDark() }
	draw()
	if recorder.frame.QueryActive || recorder.frame.DarkTheme {
		t.Fatal("expected QueryActive=false and DarkTheme=false for white theme")
	}
	app.appearance.palette.background = ui.Color{R: 20, G: 22, B: 28, A: 255}
	draw()
	if !recorder.frame.DarkTheme {
		t.Fatal("expected DarkTheme=true for dark theme")
	}
}

func TestSyncHolidayDecorationWithVisibilityCancelsDeferredShow(t *testing.T) {
	december := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.Local)
	app := bindTestApp(&App{isPrimary: true, visible: true})
	t.Cleanup(func() {
		app.stopDecorationTimer()
		app.decoration.close()
	})
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: true})
	app.scheduleHolidayDecorationOnShowAt(december, time.Hour)
	if app.decoration.showTimer == nil {
		t.Fatal("expected deferred show timer before visibility sync")
	}
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: false})
	app.syncHolidayDecorationWithVisibility(true)
	if app.decoration.showTimer != nil {
		t.Fatal("syncHolidayDecorationWithVisibility did not cancel pending show timer")
	}
}

func TestDebugHolidayDecorationOverride(t *testing.T) {
	app := bindTestApp(&App{
		isPrimary: true,
		isDev:     true,
		language: languageCatalog{translations: map[string]string{
			"ui_holiday_decorations_tips":       "Seasonal decorations",
			"ui_holiday_decoration_active":      "%s (%s to %s)",
			"ui_holiday_decoration_winter_snow": "Winter Snowfall",
			"ui_holiday_decoration_new_year":    "New Year Fireworks",
			"ui_debug_holiday_decoration":       "Holiday decoration preview",
			"ui_debug_holiday_decoration_tips":  "Preview any registered holiday decoration without changing the system date",
			"ui_debug_holiday_decoration_auto":  "Automatic",
		}},
	})
	t.Cleanup(func() {
		app.stopDecorationTimer()
		app.decoration.close()
	})

	// Debug tab includes Automatic + all registered decorations, localized cleanly.
	items := settingItems("debug", settingsData{DebugHolidayDecoration: "new_year"})
	var previewItem *settingItem
	for i := range items {
		if items[i].key == "DebugHolidayDecoration" {
			localized := app.generalSettings.localizedSettingItem(items[i])
			previewItem = &localized
			break
		}
	}
	if previewItem == nil {
		t.Fatal("DebugHolidayDecoration missing from debug tab items")
	}
	all := decoration.All()
	if len(previewItem.choices) != len(all)+1 || previewItem.choices[0].value != "" || previewItem.choices[0].label != "Automatic" {
		t.Fatalf("unexpected DebugHolidayDecoration choices: %+v", previewItem.choices)
	}
	if previewItem.value != "new_year" {
		t.Fatalf("previewItem.value = %q, want new_year", previewItem.value)
	}
	foundNewYear := false
	for _, ch := range previewItem.choices {
		if ch.value == "new_year" {
			if ch.label != "New Year Fireworks" {
				t.Fatalf("expected localized label New Year Fireworks, got %q", ch.label)
			}
			foundNewYear = true
		}
	}
	if !foundNewYear {
		t.Fatal("new_year choice missing from DebugHolidayDecoration")
	}

	// Out-of-season date and HolidayDecorations=false still resolve to the persisted override in dev mode.
	july := time.Date(2026, time.July, 1, 12, 0, 0, 0, time.Local)
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: false, DebugHolidayDecoration: "new_year"})
	if d, _ := app.activeHolidayDecoration(july); d == nil || d.ID != "new_year" {
		t.Fatalf("activeHolidayDecoration(july) = %+v, want new_year", d)
	}
	if got := app.holidayDecorationDescription(july); got != "Seasonal decorations\nNew Year Fireworks (2026-12-30 to 2027-01-03)" {
		t.Fatalf("description during override = %q", got)
	}

	// Resetting to Automatic restores normal calendar behavior.
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: true, DebugHolidayDecoration: ""})
	if d, _ := app.activeHolidayDecoration(july); d != nil {
		t.Fatalf("expected nil after resetting override, got %+v", d)
	}

	// Non-dev mode ignores persisted debug overrides.
	app.isDev = false
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: false, DebugHolidayDecoration: "new_year"})
	if app.debugHolidayDecoration() != nil {
		t.Fatal("non-dev mode must ignore debug holiday decoration overrides")
	}
}

func TestHolidayDecorationPrimaryLauncherOnly(t *testing.T) {
	december := time.Date(2026, time.December, 8, 12, 0, 0, 0, time.Local)
	app := bindTestApp(&App{
		isPrimary: false,
		isDev:     true,
		visible:   true,
	})
	t.Cleanup(func() {
		app.stopDecorationTimer()
		app.decoration.close()
	})
	app.generalSettings.ApplyData(settingsData{HolidayDecorations: true, DebugHolidayDecoration: "lunar_new_year"})

	if app.holidayDecorationsEnabled() {
		t.Fatal("secondary launcher instances must not enable holiday decorations")
	}

	app.scheduleHolidayDecorationOnShowAt(december, time.Hour)
	if app.decoration.showTimer != nil {
		t.Fatal("secondary launcher must not arm a deferred show timer")
	}

	app.syncHolidayDecorationWithVisibility(true)
	if app.decorationTimer != nil || app.decoration.active || app.decoration.definition != nil {
		t.Fatalf("secondary launcher must not activate holiday decorations, got timer=%v active=%v def=%v",
			app.decorationTimer != nil, app.decoration.active, app.decoration.definition)
	}
}

// Clipping a theme accessory must never shift its waterline below the owner.
func TestClippedThemeAccessoryAlignment(t *testing.T) {
	a := &App{}
	a.decoration.motion = &themeMotion{}
	owner := ui.Rect{X: -900, Y: -26, Width: 720, Height: 300}
	for _, scale := range []float32{1, 1.5, 2} {
		target := decorationBounds(owner, screen.Rect{X: -1000, Y: -78, Width: 1000, Height: 700}, 80*scale, a.holidayDecorationOverlap())
		if target.Height != 52 || target.Y+target.Height != owner.Y {
			t.Fatalf("scale %v: %+v", scale, target)
		}
	}
}

func TestThemeTopDecorationReusedAcrossHide(t *testing.T) {
	outer := &common.ThemeOuterDecoration{
		Insets:         common.ThemeInsets{Top: 24},
		ThemeViewLayer: common.ThemeViewLayer{View: []byte(`{"version":1,"root":{"type":"view","props":{"style":{"width":8,"height":8,"backgroundColor":"#ffffff"}}}}`)},
	}
	set := loadThemeSurfaces(common.ThemeSurfaces{
		"App": {WoxView: &common.ThemeViewLayers{OuterDecoration: outer}},
	}, nil)
	app := bindTestApp(&App{isPrimary: true})
	app.appearance.palette.Surfaces = set
	app.visible = true
	app.resetThemeMotion(true)
	app.motion.waitingForWake = false

	win := &ui.ManagedWindow{}
	oldMotion := app.motion
	weakOld := weak.Make(oldMotion)
	s := &app.decoration
	s.window = win
	s.themeSource = set
	s.motion = oldMotion
	s.active = true

	// Hide with the same top-only theme active: keep the window and themeSource,
	// deactivate, and release s.motion so the old playback can be collected.
	app.visible = false
	app.resetThemeMotion(false)
	app.syncHolidayDecorationWithVisibility(false)
	oldMotion = nil
	runtime.GC()
	runtime.GC()

	if s.window != win || s.themeSource != set || s.active || s.motion != nil {
		t.Fatalf("hide did not retain top theme window cleanly: window=%v themeSource=%v active=%t motion=%v",
			s.window != nil, s.themeSource != nil, s.active, s.motion != nil)
	}
	if weakOld.Value() != nil {
		t.Fatal("reused top decoration window pinned the previous themeMotion")
	}

	// Switching away from the theme while hidden must close and clear themeSource.
	app.appearance.palette.Surfaces = nil
	app.resetThemeMotion(false)
	app.syncHolidayDecorationWithVisibility(false)
	if s.themeSource != nil {
		t.Fatal("switching themes while hidden did not release retained themeSource")
	}
}

func TestThemeTopPointerSurvivesMotionReplace(t *testing.T) {
	drags := 0
	start := func() { drags++ }
	first := &themeMotion{outer: &common.ThemeOuterDecoration{Draggable: true}}
	weakFirst := weak.Make(first)
	s := holidayDecorationWindow{active: true, motion: first}
	pointer := s.topThemePointer(start)
	if pointer == nil {
		t.Fatal("expected drag handler for draggable top exterior")
	}
	press := ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary}
	pointer(press)
	if drags != 1 {
		t.Fatalf("initial drag count = %d, want 1", drags)
	}

	// Simulate hide + re-show mounting a fresh themeMotion for the same reused window.
	s.active = false
	s.motion = nil
	first = nil
	runtime.GC()
	runtime.GC()
	if weakFirst.Value() != nil {
		t.Fatal("topThemePointer pinned replaced themeMotion")
	}
	pointer(press)
	if drags != 1 {
		t.Fatalf("inactive reused window started drag: %d", drags)
	}

	s.active = true
	s.motion = &themeMotion{outer: &common.ThemeOuterDecoration{Draggable: true}}
	pointer(press)
	if drags != 2 {
		t.Fatalf("reused window drag count after remount = %d, want 2", drags)
	}

	s.motion = &themeMotion{outer: &common.ThemeOuterDecoration{Draggable: false}}
	pointer(press)
	if drags != 2 {
		t.Fatalf("non-draggable motion started drag: %d", drags)
	}
}

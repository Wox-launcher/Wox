package launcher

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"wox/ui/launcher/decoration"
	ui "wox/ui/runtime"
	"wox/util"
	"wox/util/screen"
)

const holidayDecorationShowDelay = 50 * time.Millisecond

func (a *App) holidayDecorationContext() decoration.Context {
	return decoration.Context{
		LangCode: a.currentLangCode(),
		Timezone: decoration.LocalTimezone(),
	}
}

func (a *App) debugHolidayDecoration() *decoration.Definition {
	if !a.isDev || a.generalSettings == nil {
		return nil
	}
	return decoration.ByID(a.generalSettings.Data().DebugHolidayDecoration)
}

func (a *App) activeHolidayDecoration(now time.Time) (*decoration.Definition, decoration.Period) {
	if d := a.debugHolidayDecoration(); d != nil {
		return d, d.PeriodStartingIn(now.Year(), now.Location())
	}
	return decoration.Active(now, a.holidayDecorationContext())
}

// holidayDecorationWindow owns a passive surface above one launcher. All state and
// frame callbacks live on the UI thread, independently of launcher repainting.
type holidayDecorationWindow struct {
	window                   *ui.ManagedWindow
	bounds                   ui.Rect
	display                  screen.Display
	active, placementPending bool
	opening                  bool
	followsParent            bool
	nativeAccessory          bool
	ownerHeight              float32
	started, lastFrame       time.Time
	density, radius          float32
	definition               *decoration.Definition
	effect                   decoration.Effect
	edge                     decoration.LauncherEdge
	invalidateEdge           func(ui.Rect) error
	isQueryActive            func() bool
	isDarkTheme              func() bool
	translate                func(string) string
	measureText              func(string, ui.TextStyle) (ui.TextMetrics, error)
	showTimer                *time.Timer
	showGeneration           uint64
}

func (s *holidayDecorationWindow) cancelPendingShow() {
	if s.showTimer != nil {
		s.showTimer.Stop()
		s.showTimer = nil
	}
	s.showGeneration++
}

// scheduleHolidayDecorationOnShow defers decoration attachment and GPU work past the
// launcher wake critical path so focus, IME switching, input, and initial results land first.
func (a *App) scheduleHolidayDecorationOnShow() {
	a.scheduleHolidayDecorationOnShowAt(time.Now(), holidayDecorationShowDelay)
}

func (a *App) scheduleHolidayDecorationOnShowAt(now time.Time, delay time.Duration) {
	s := &a.decoration
	activeDecoration, _ := a.activeHolidayDecoration(now)
	if !a.holidayDecorationsEnabled() || s.active || activeDecoration == nil {
		a.syncHolidayDecoration()
		return
	}
	if a.isDestroyed() {
		return
	}
	s.cancelPendingShow()
	generation := s.showGeneration
	post := a.uiPost
	if post == nil {
		post = ui.Post
	}
	s.showTimer = time.AfterFunc(delay, func() {
		_ = post(func() {
			if a.isDestroyed() || a.decoration.showGeneration != generation {
				return
			}
			a.decoration.showTimer = nil
			a.syncHolidayDecoration()
		})
	})
}

// scheduleDecorationPlacement defers until native move/resize finishes. Several
// notifications can describe a single drag or DPI transition.
func (a *App) scheduleDecorationPlacement() {
	if !a.isPrimary {
		return
	}
	s := &a.decoration
	launcherVisible := a.visible && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible
	if s.window == nil || !launcherVisible || s.placementPending || s.showTimer != nil {
		return
	}
	// Native top accessories track owner width and position in the platform backend;
	// avoid posting a full decoration sync and Bounds() query on every result resize.
	if s.nativeAccessory && s.active {
		if a.requestedWindowBounds.Height > 0 {
			s.ownerHeight = a.requestedWindowBounds.Height
		}
		return
	}
	s.placementPending = true
	post := a.uiPost
	if post == nil {
		post = ui.Post
	}
	if err := post(func() {
		s.placementPending = false
		if s.window != nil && a.visible && s.showTimer == nil && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible {
			a.syncHolidayDecoration()
		}
	}); err != nil {
		s.placementPending = false
	}
}

// Holiday decorations apply only to the primary launcher window, not secondary sessions
// such as QuickJump, tray queries, or quick-look previews.
func (a *App) holidayDecorationsEnabled() bool {
	return a.isPrimary && a.generalSettings != nil && (a.generalSettings.Data().HolidayDecorations || a.debugHolidayDecoration() != nil) && !a.appearance.palette.Surfaces.UsesImages()
}

// Settings can be open while the launcher is hidden, so resolve the calendar
// directly instead of reading the last effect painted by the accessory window.
func (a *App) holidayDecorationDescription(now time.Time) string {
	description := a.language.translate("i18n:ui_holiday_decorations_tips")
	if a.holidayDecorationsEnabled() {
		if d, period := a.activeHolidayDecoration(now); d != nil {
			description += "\n" + fmt.Sprintf(a.language.translate("i18n:ui_holiday_decoration_active"), a.language.translate(d.NameKey),
				period.From.Format(time.DateOnly), period.Through.Format(time.DateOnly))
		}
	}
	return description
}

// prepareEmbeddedHolidayDecorationBeforeShow attaches Linux's embedded top accessory
// before launcher.Show maps the toplevel, avoiding a post-map Wayland layer-shell
// resize and top-margin jump after the launcher is already visible.
func (a *App) prepareEmbeddedHolidayDecorationBeforeShow() {
	if !a.isPrimary || runtime.GOOS != "linux" || a.isDestroyed() || a.launcher == nil || a.window == nil || !a.visible {
		return
	}
	a.syncHolidayDecorationWithVisibility(true)
}

// syncHolidayDecoration applies the live preference and shares the local-date
// rollover between the accessory and its status in Settings.
func (a *App) syncHolidayDecoration() {
	launcherVisible := a.visible && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible
	a.syncHolidayDecorationWithVisibility(launcherVisible)
}

func (a *App) syncHolidayDecorationWithVisibility(launcherVisible bool) {
	s := &a.decoration
	s.cancelPendingShow()
	if !a.holidayDecorationsEnabled() {
		a.stopDecorationTimer()
		s.close()
		return
	}
	if !launcherVisible && !a.settingsWindow.open {
		a.stopDecorationTimer()
		s.hide()
		return
	}
	now := time.Now()
	if a.decorationTimer == nil {
		// Use the next local calendar day rather than a 24-hour interval across DST.
		next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		var timer *time.Timer
		timer = time.AfterFunc(next.Sub(now), func() {
			_ = ui.Post(func() {
				if a.decorationTimer == timer {
					a.decorationTimer = nil
					a.syncHolidayDecoration()
					if a.settingsWindow.open && a.settingsWindow.tab == "appearance" {
						a.settingsWindow.invalidateSettingsWindow()
					}
				}
			})
		})
		a.decorationTimer = timer
	}
	if !launcherVisible {
		s.hide()
		return
	}
	definition, _ := a.activeHolidayDecoration(now)
	if definition != s.definition {
		s.close()
		s.definition = definition
		if definition != nil {
			s.effect = definition.New()
		}
	}
	if definition == nil {
		return
	}
	if err := a.placeHolidayDecoration(); err != nil {
		s.close()
		util.GetLogger().Warn(a.lifecycleCtx, "place holiday decoration: "+err.Error())
	}
}

// placeHolidayDecoration anchors the passive window to its owner's current native monitor.
func (a *App) placeHolidayDecoration() error {
	s := &a.decoration
	owner, err := a.window.Bounds()
	if err != nil {
		return err
	}
	density := a.appearance.densityMetrics.normalized().scale
	height := s.definition.Height * density
	radius := ui.DefaultWindowCornerRadius
	if authored := a.appearance.palette.AppBorderRadius; authored != nil {
		radius = max(0, float32(*authored))
	}
	radius = max(0, min(radius, owner.Height/2, owner.Width/2))
	refreshAttachment := !s.active || s.density != density
	repaint := s.active && (s.radius != radius || s.density != density)
	s.radius, s.density = radius, density
	if s.window == nil {
		win, _, err := a.windows.Open(a.windowID+".holiday-decoration", ui.WindowOptions{
			Title: "Wox Holiday Decorations", Size: ui.Size{Width: owner.Width, Height: height},
			Transparent: true, Nonactivating: true, Topmost: true, OnFrame: s.draw,
			OnClosed: func() {
				s.cancelPendingShow()
				generation := s.showGeneration
				s.setLauncherEdge(decoration.LauncherEdge{})
				*s = holidayDecorationWindow{showGeneration: generation}
			},
		})
		if err != nil {
			return err
		}
		s.window = win
		s.invalidateEdge = a.window.InvalidateRect
		s.isQueryActive = a.holidayDecorationQueryActive
		s.isDarkTheme = func() bool { return a.appearance.palette.isDark() }
		s.translate = a.language.translate
		s.measureText = win.Window().MeasureText
		if err := win.Window().SetPointerPassthrough(true); err != nil {
			return err
		}
	}
	if repaint {
		_ = s.window.Window().Invalidate()
	}
	if refreshAttachment {
		err := s.window.Window().SetTopAccessory(a.window, height)
		if err != nil && !errors.Is(err, ui.ErrPlatformUnsupported) {
			return err
		}
		s.nativeAccessory = err == nil
	}
	if s.nativeAccessory {
		s.ownerHeight = owner.Height
		if !s.active {
			s.active = true
			if s.started.IsZero() {
				s.started = time.Now()
			}
			_, err = s.window.ShowInactive()
		}
		return err
	}
	displays, err := screen.ListDisplays()
	if err != nil {
		return err
	}
	display, err := a.window.BoundsDisplay(owner, true, displays)
	if err != nil {
		return err
	}
	workArea := display.WorkArea
	if workArea.IsEmpty() {
		workArea, _ = launcherWorkAreaAt(owner.X+owner.Width/2, owner.Y, displays)
	}
	target := decorationBounds(owner, workArea, height, a.holidayDecorationOverlap())
	if owner.Y-target.Y < 2 {
		s.hide()
		s.setLauncherEdge(decoration.LauncherEdge{})
		return nil
	}
	if s.needsPlacement(target, owner.Height, display) {
		if err := s.window.Window().SetBoundsOnDisplay(target, display); err != nil {
			return err
		}
	}
	s.bounds, s.display, s.ownerHeight = target, display, owner.Height
	if !s.active {
		s.active = true
		if s.started.IsZero() {
			s.started = time.Now()
		}
		if _, err := s.window.ShowInactive(); err != nil {
			return err
		}
		err := s.window.Window().SetMoveParent(a.window)
		if err != nil && !errors.Is(err, ui.ErrPlatformUnsupported) {
			return err
		}
		s.followsParent = err == nil
	}
	return nil
}

// AppKit translates an attached window during the drag. Writing the changed
// desktop origin back would race that translation. A resize of either window
// can still change the top-edge anchor, including clipping near the menu bar.
func (s *holidayDecorationWindow) needsPlacement(target ui.Rect, ownerHeight float32, display screen.Display) bool {
	if s.followsParent {
		return target.Width != s.bounds.Width || target.Height != s.bounds.Height || ownerHeight != s.ownerHeight
	}
	return target != s.bounds || display != s.display
}

// macOS system-material windows draw a 1pt bright rim along their top edge.
// Extending the child snow window down by 1pt lets the snow bank cover that
// rim seamlessly while keeping the transparent rounded corners intact.
func (a *App) holidayDecorationOverlap() float32 {
	if runtime.GOOS == "darwin" && !a.appearance.palette.AppWindowChrome {
		return 1
	}
	return 0
}

// Restrict the decoration to the owner's logical work area. Its lower edge normally
// ends at the launcher edge, or extends across the native 1pt macOS top rim when
// requested, even when only a sliver of sky fits above the launcher.
func decorationBounds(owner ui.Rect, workArea screen.Rect, height, overlap float32) ui.Rect {
	if !workArea.IsEmpty() {
		height = min(height, max(0, owner.Y-float32(workArea.Y)))
	}
	if height <= 0 {
		return ui.Rect{X: owner.X, Y: owner.Y, Width: owner.Width, Height: 0}
	}
	overlap = min(max(0, overlap), max(0, owner.Height))
	return ui.Rect{X: owner.X, Y: owner.Y - height, Width: owner.Width, Height: height + overlap}
}

func (s *holidayDecorationWindow) hide() {
	s.cancelPendingShow()
	if !s.active {
		return
	}
	// Keep s.started across hide/show cycles so snow continues accumulating while
	// hidden without running animation frames in the background.
	s.active = false
	s.lastFrame = time.Time{}
	if s.followsParent {
		_ = s.window.Window().SetMoveParent(nil)
		s.followsParent = false
		// The native drag may have moved the child since the last Go callback.
		s.bounds = ui.Rect{}
	}
	_ = s.window.Window().StopAnimationFrames()
	_ = s.window.Hide()
	if s.nativeAccessory {
		_ = s.window.Window().SetTopAccessory(nil, 0)
		s.nativeAccessory = false
	}
}

func (s *holidayDecorationWindow) close() {
	s.cancelPendingShow()
	s.started = time.Time{}
	if s.window == nil {
		return
	}
	s.setLauncherEdge(decoration.LauncherEdge{})
	s.hide()
	_ = s.window.Close()
}

func (a *App) stopDecorationTimer() {
	if a.decorationTimer != nil {
		a.decorationTimer.Stop()
		a.decorationTimer = nil
	}
}

// Each effect owns its paint state. Static decorations can stop after one frame.
func (s *holidayDecorationWindow) draw(list *ui.DisplayList, frame ui.FrameInfo) {
	list.Clear(ui.Color{})
	if !s.active || s.effect == nil || s.window == nil {
		return
	}
	now := time.Now()
	var elapsed, delta time.Duration
	if !s.started.IsZero() {
		elapsed = now.Sub(s.started)
	}
	if !s.lastFrame.IsZero() {
		delta = now.Sub(s.lastFrame)
	}
	result := s.effect.Draw(list, decoration.Frame{FrameInfo: frame, Now: now, Elapsed: elapsed, Density: s.density,
		CornerRadius: s.radius, LauncherHeight: s.ownerHeight, VisibleDelta: delta, JustOpened: s.opening,
		QueryActive: s.isQueryActive != nil && s.isQueryActive(),
		DarkTheme:   s.isDarkTheme != nil && s.isDarkTheme(),
		Translate:   s.translate,
		MeasureText: s.measureText})
	s.lastFrame, s.opening = now, false
	s.setLauncherEdge(result.Edge)
	if result.Animate {
		_ = s.window.Window().RequestAnimationFrame()
	}
}

func (a *App) holidayDecorationQueryActive() bool {
	if a.querySession.query.QueryText != "" {
		return true
	}
	if a.querySession.editor != nil {
		state := a.querySession.editor.State()
		return state.Text != "" || state.Composition != ""
	}
	return false
}

// Repaint both footprints so shrinking or removing a decoration clears its old tips.
func (s *holidayDecorationWindow) setLauncherEdge(edge decoration.LauncherEdge) {
	if edge == s.edge {
		return
	}
	previous := s.edge
	s.edge = edge
	if s.invalidateEdge == nil {
		return
	}
	if previous.Image != edge.Image || previous.Size != edge.Size {
		_ = s.invalidateEdge(ui.Rect{Width: max(previous.Size.Width, edge.Size.Width), Height: max(previous.Size.Height, edge.Size.Height)})
	}
	if previous.Detail != edge.Detail {
		// The window coalesces old and new damage before the next presentation.
		if previous.Detail != nil {
			_ = s.invalidateEdge(previous.Detail.Bounds())
		}
		if edge.Detail != nil {
			_ = s.invalidateEdge(edge.Detail.Bounds())
		}
	}
}

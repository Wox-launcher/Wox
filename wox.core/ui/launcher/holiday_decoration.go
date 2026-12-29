package launcher

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"weak"

	"wox/ui/launcher/component"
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

// holidayDecorationWindow owns a nonactivating surface above one launcher. All state and
// frame callbacks live on the UI thread, independently of launcher repainting.
type holidayDecorationWindow struct {
	motion                   *themeMotion
	themeSource              *component.ThemeSurfaceSet
	outer                    *outerCanvas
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
	// WoxView starts both windows from the owner's first native present.
	if a.motion != nil && a.motion.waitingForWake {
		return
	}
	a.scheduleHolidayDecorationOnShowAt(time.Now(), holidayDecorationShowDelay)
}

func (a *App) scheduleHolidayDecorationOnShowAt(now time.Time, delay time.Duration) {
	s := &a.decoration
	activeDecoration, _ := a.activeHolidayDecoration(now)
	if s.active || (!a.hasThemeExterior() && (!a.holidayDecorationsEnabled() || activeDecoration == nil)) {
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
	if (s.window == nil && s.outer == nil) || !launcherVisible || s.placementPending || s.showTimer != nil {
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
		if (s.window != nil || s.outer != nil) && a.visible && s.showTimer == nil && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible {
			a.syncHolidayDecoration()
		}
	}); err != nil {
		s.placementPending = false
	}
}

// Holiday decorations apply only to the primary launcher window, not secondary sessions
// such as QuickJump, tray queries, or quick-look previews.
func (a *App) holidayDecorationsEnabled() bool {
	return a.isPrimary && a.generalSettings != nil && (a.generalSettings.Data().HolidayDecorations || a.debugHolidayDecoration() != nil) && !a.appearance.palette.Surfaces.UsesImages() && !a.appearance.palette.Surfaces.UsesWoxView()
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

func (a *App) hasThemeExterior() bool {
	m := a.motion
	if !a.isPrimary || m == nil || !m.exterior.hasContent() {
		return false
	}
	// Only the embedded Linux top accessory needs geometry before the first
	// present. The outer strips are independent and can wait on every platform.
	if m.waitingForWake && (runtime.GOOS != "linux" || m.outer == nil || !topStripOnly(m.outer.Insets)) {
		return false
	}
	return !launcherPreviewOnly(viewSnapshot{show: a.show, results: a.resultList.results, selected: a.resultList.selected, layout: a.previews.selectedPreviewLayout()})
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
	canReuseTopThemeWindow := s.window != nil && s.outer == nil && s.themeSource != nil &&
		a.motionPlan != nil && a.motionPlan.source == s.themeSource && a.motionPlan.hasTopOnlyExterior()
	if s.motion != nil && (s.motion != a.motion || !a.hasThemeExterior()) {
		if canReuseTopThemeWindow {
			s.hide()
			s.motion.accessory.stop()
			s.motion = nil
		} else {
			s.close()
		}
	}
	if s.themeSource != nil && !canReuseTopThemeWindow {
		s.close()
	}
	if a.hasThemeExterior() {
		a.stopDecorationTimer()
		if !launcherVisible {
			s.hide()
			return
		}
		if s.motion != a.motion {
			if s.window != nil && !canReuseTopThemeWindow {
				s.close()
			}
			s.definition, s.effect = nil, nil
			s.motion = a.motion
			if a.motion != nil && a.motion.outer != nil && topStripOnly(a.motion.outer.Insets) {
				s.themeSource = a.motion.source
			} else {
				s.themeSource = nil
			}
		}
		if err := a.placeHolidayDecoration(); err != nil {
			s.close()
			util.GetLogger().Warn(a.lifecycleCtx, "place theme decoration: "+err.Error())
		}
		return
	}
	if canReuseTopThemeWindow {
		a.stopDecorationTimer()
		return
	}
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

// topThemePointer forwards primary presses on a reused top accessory window to the
// launcher without capturing any specific themeMotion instance.
func (s *holidayDecorationWindow) topThemePointer(startDrag func()) func(ui.PointerEvent) {
	if s.motion == nil || s.motion.outer == nil || !s.motion.outer.Draggable {
		return nil
	}
	return func(event ui.PointerEvent) {
		if s.active && s.motion != nil && s.motion.outer != nil && s.motion.outer.Draggable && event.Kind == ui.PointerDown && event.Button == ui.PointerButtonPrimary {
			startDrag()
		}
	}
}

// A draggable exterior passes the original press to the
// window manager while it is current, even though it belongs to the child.
func (s *holidayDecorationWindow) outerPointer(startDrag func()) func(ui.PointerEvent) {
	if s.motion == nil || s.motion.outer == nil || !s.motion.outer.Draggable {
		return nil
	}
	// Weakly reference the active playback so a retained pointer callback never pins old theme surfaces.
	motion := weak.Make(s.motion)
	return func(event ui.PointerEvent) {
		if s.active && s.motion != nil && s.motion == motion.Value() && event.Kind == ui.PointerDown && event.Button == ui.PointerButtonPrimary {
			startDrag()
		}
	}
}

// placeHolidayDecoration anchors the accessory to its owner's current native monitor.
func (a *App) placeHolidayDecoration() error {
	s := &a.decoration
	owner, err := a.window.Bounds()
	if err != nil {
		return err
	}
	density := a.appearance.densityMetrics.normalized().scale
	var height float32
	if m := s.motion; m != nil {
		if !topStripOnly(m.outer.Insets) {
			return a.placeOuterCanvas(owner, density)
		}
		height = float32(m.outer.Insets.Top) * density
		m.accessory.invalidate = func(ui.Rect) {
			if s.motion == m && s.active && s.window != nil {
				_ = s.window.Window().Invalidate()
			}
		}
	} else {
		height = s.definition.Height * density
	}
	radius := ui.DefaultWindowCornerRadius
	if authored := a.appearance.palette.AppBorderRadius; authored != nil {
		radius = max(0, float32(*authored))
	}
	radius = max(0, min(radius, owner.Height/2, owner.Width/2))
	refreshAttachment := !s.active || s.density != density
	repaint := (s.active && (s.radius != radius || s.density != density)) || (s.window != nil && !s.active && s.motion != nil)
	s.radius, s.density = radius, density
	if s.window == nil {
		onPointer := s.topThemePointer(a.startLauncherDrag)
		win, _, err := a.windows.Open(a.windowID+".holiday-decoration", ui.WindowOptions{
			Title: "Wox Holiday Decorations", Size: ui.Size{Width: owner.Width, Height: height},
			Transparent: true, Nonactivating: true, Topmost: true, OnFrame: s.draw, OnPointer: onPointer,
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
		if err := win.Window().SetPointerPassthrough(onPointer == nil); err != nil {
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
	if owner.Y-target.Y <= 0 || s.motion == nil && owner.Y-target.Y < 2 {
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
	// Only built-in holiday effects cover the native rim. A theme's bottom
	// edge stays at the owner even when the work area clips its top.
	if runtime.GOOS == "darwin" && a.decoration.motion == nil && !a.appearance.palette.AppWindowChrome {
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
	if s.motion != nil {
		s.motion.accessory.stop()
	}
	s.lastFrame = time.Time{}
	if s.outer != nil {
		s.outer.close()
		s.outer = nil
		return
	}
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
	if s.motion != nil {
		s.motion.accessory.stop()
		s.motion = nil
	}
	s.cancelPendingShow()
	s.started = time.Time{}
	if s.outer != nil {
		s.outer.close()
		s.outer = nil
		s.active = false
	}
	s.themeSource = nil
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
	if s.active && s.window != nil && s.motion != nil {
		s.drawOuterHeader(list, frame)
		return
	}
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

// Paint at the requested logical height even when only the bottom strip fits.
// The accessory's first visible frame starts the event, after native attachment.
func (s *holidayDecorationWindow) drawOuterHeader(list *ui.DisplayList, frame ui.FrameInfo) {
	m := s.motion
	scale := s.density
	if m.waitingForWake || scale <= 0 || frame.Size.Height <= 0 {
		return
	}
	list.RasterScale = frame.Scale
	previous := list.SetPaintFilter(m.outerFilter)
	defer list.SetPaintFilter(previous)
	list.PushClipRect(ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height})
	height := float32(m.outer.Insets.Top)
	top := min(0, frame.Size.Height-height*scale)
	list.PushTransform(ui.ScaleTransform(scale, scale).Then(ui.TranslationTransform(0, top)))
	m.exterior.visibleStrips = &[4]ui.Rect{{Y: -top / scale, Width: frame.Size.Width / scale, Height: height + top/scale}}
	m.exterior.paint(list, ui.Rect{Width: frame.Size.Width / scale, Height: height}, 0)
	list.PopTransform()
	list.PopClipRect()
	if !m.exterior.hasContent() {
		_ = ui.Post(func() {
			if s.motion == m && !m.exterior.hasContent() {
				s.close()
			}
		})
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

package launcher

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"weak"

	"wox/common"
	"wox/ui/launcher/component"
	"wox/ui/launcher/decoration"
	"wox/ui/launcher/decoration/calendar"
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
	return calendar.ByID(a.generalSettings.Data().DebugHolidayDecoration)
}

func (a *App) activeHolidayDecoration(now time.Time) (*decoration.Definition, decoration.Period) {
	if d := a.debugHolidayDecoration(); d != nil {
		return d, d.PeriodStartingIn(now.Year(), now.Location())
	}
	return calendar.Active(now, a.holidayDecorationContext())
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
	scene                    decoration.Scene

	plan           *themeMotionPlan
	edge           decoration.LauncherEdge
	invalidateEdge func(ui.Rect) error
	isQueryActive  func() bool
	isDarkTheme    func() bool
	translate      func(string) string
	measureText    func(string, ui.TextStyle) (ui.TextMetrics, error)
	preparation    *holidayPreparation
}

// Only the UI thread reads these fields. The worker returns the job pointer
// to distinguish successive preparations with identical viewport inputs.
type holidayPreparation struct {
	request    decoration.PrepareRequest
	needsPaint bool
}

// Hidden windows retain the same seasonal clock but never pre-mount a new scene.
func (a *App) currentHolidayDefinition(visible bool) *decoration.Definition {
	if !a.holidayDecorationsEnabled() || !visible && a.decoration.definition == nil {
		return nil
	}
	def, _ := a.activeHolidayDecoration(time.Now())
	if !visible && def != a.decoration.definition {
		return nil
	}
	return def
}

// resolveHolidayPlan chooses the seasonal layer source without changing the user's
// palette or treating the resulting WoxView layers as a user theme.
func (a *App) resolveHolidayPlan(def *decoration.Definition) *themeMotionPlan {
	s := &a.decoration
	if s.definition == def {
		return s.plan
	}
	// Retire the old edge, animation origin and pending work together. The
	// first visible pose of a new season must not inherit the previous clock.
	opening := s.opening
	s.close()
	s.opening = opening
	if def == nil {
		return nil
	}
	scene := def.New()
	art, err := scene.Compile()
	if err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "compile holiday decoration: "+err.Error())
		return nil
	}
	outer := &common.ThemeOuterDecoration{Insets: common.ThemeInsets{Top: int(def.Height)}, Draggable: true}
	foreground := &common.ThemeViewLayer{}
	set := component.LoadThemeSurfaces(common.ThemeSurfaces{
		"App": {WoxView: &common.ThemeViewLayers{OuterDecoration: outer, Foreground: foreground}},
	}, nil)
	s.definition, s.scene = def, scene
	s.plan = &themeMotionPlan{source: set, layers: map[*common.ThemeViewLayer]motionDocuments{
		&outer.ThemeViewLayer: {steady: art.Outer},
		foreground:            {steady: art.Foreground},
	}}
	return s.plan
}

// Prepare generated atlases on the undecorated wake frame.
func (a *App) prepareHolidayDecorationForFrame(size ui.Size, scale, density float32, palette *uiPalette) {
	s := &a.decoration
	if s.scene == nil || a.isDestroyed() {
		return
	}
	prep := s.scene
	radius := holidayRadius(size, palette)
	req := decoration.PrepareRequest{
		Width:        size.Width,
		Scale:        scale,
		Density:      density,
		CornerRadius: radius,
		DarkTheme:    palette != nil && palette.isDark(),
	}
	if s.preparation != nil {
		if s.preparation.request == req {
			return
		}
		s.preparation = nil
	}
	if !prep.NeedsPrepare(req) {
		return
	}
	post := a.uiPost
	if post == nil {
		post = ui.Post
	}
	job := &holidayPreparation{request: req}
	s.preparation = job
	finish := func(commit func()) {
		_ = post(func() {
			if a.isDestroyed() || s.preparation != job {
				return
			}
			s.preparation = nil
			if commit != nil {
				commit()
			}
			// A reduced-motion scene has no timer to retry a deferred paint.
			if job.needsPaint && s.active && s.motion != nil && s.motion.accessory.invalidate != nil {
				s.motion.accessory.invalidate(ui.Rect{})
			}
		})
	}
	util.Go(a.lifecycleCtx, "prepare holiday decoration assets", func() {
		finish(prep.Prepare(req))
	}, func() {
		// Fall back to normal drawing on failure, never race a slow worker
		// by starting a second copy of the same rasterization on a timer.
		finish(nil)
	})
}

// Both built-in and external layers are attached by onThemeFramePresented.
// A synchronous present can consume pendingMotion before Show returns.
func (a *App) scheduleHolidayDecorationOnShow() {
	if a.motion == nil || !a.motion.waitingForWake {
		a.syncHolidayDecoration()
	}
}

// scheduleDecorationPlacement defers until native move/resize finishes. Several
// notifications can describe a single drag or DPI transition.
func (a *App) scheduleDecorationPlacement() {
	if !a.isPrimary {
		return
	}
	s := &a.decoration
	launcherVisible := a.visible && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible
	if a.motion != nil && a.motion.waitingForWake || (s.window == nil && s.outer == nil) || !launcherVisible || s.placementPending {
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
		if (s.window != nil || s.outer != nil) && a.visible && a.launcher != nil && a.launcher.Lifecycle() == ui.WindowLifecycleVisible {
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

	enabled := a.holidayDecorationsEnabled()
	if enabled && (launcherVisible || a.settingsWindow.open) {
		a.scheduleHolidayRollover()
	} else {
		a.stopDecorationTimer()
	}
	// Calendar, language and settings changes can switch the source while
	// the launcher is already visible, without another show transaction.
	if a.currentHolidayDefinition(launcherVisible) != s.definition {
		a.resetThemeMotion(false)
	}
	if launcherVisible && a.motion != nil && a.motion.waitingForWake && !a.hasThemeExterior() {
		return
	}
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
		if !launcherVisible {
			s.hide()
			return
		}
		if s.motion != a.motion {
			if s.window != nil && !canReuseTopThemeWindow {
				s.close()
			}
			s.motion = a.motion
			if topStripOnly(a.motion.outer.Insets) {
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
	if !canReuseTopThemeWindow && !enabled {
		s.close()
	}
}

// Settings and the launcher share one local-day rollover timer.
func (a *App) scheduleHolidayRollover() {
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
}

// Use identical geometry for speculative artwork and the actual attachment.
func holidayRadius(size ui.Size, palette *uiPalette) float32 {
	radius := ui.DefaultWindowCornerRadius
	if palette != nil && palette.AppBorderRadius != nil {
		radius = float32(*palette.AppBorderRadius)
	}
	return max(0, min(radius, size.Height/2, size.Width/2))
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
	m := s.motion
	if !topStripOnly(m.outer.Insets) {
		return a.placeOuterCanvas(owner, density)
	}
	height := float32(m.outer.Insets.Top) * density
	m.accessory.invalidate = func(ui.Rect) {
		if s.motion == m && s.active && s.window != nil {
			_ = s.window.Window().Invalidate()
		}
	}
	radius := holidayRadius(ui.Size{Width: owner.Width, Height: owner.Height}, &a.appearance.palette)
	refreshAttachment := !s.active || s.density != density
	repaint := (s.active && (s.radius != radius || s.density != density)) || (s.window != nil && !s.active)
	s.radius, s.density = radius, density
	if s.window == nil {
		onPointer := s.topThemePointer(a.startLauncherDrag)
		win, _, err := a.windows.Open(a.windowID+".holiday-decoration", ui.WindowOptions{
			Title: "Wox Holiday Decorations", Size: ui.Size{Width: owner.Width, Height: height},
			Transparent: true, Nonactivating: true, Topmost: true, OnFrame: s.draw, OnPointer: onPointer,
			OnClosed: func() {
				s.setLauncherEdge(decoration.LauncherEdge{})
				*s = holidayDecorationWindow{}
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
	if owner.Y-target.Y <= 0 || s.scene != nil && owner.Y-target.Y < 2 {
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
	if runtime.GOOS == "darwin" && a.decoration.scene != nil && !a.appearance.palette.AppWindowChrome {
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

func (s *holidayDecorationWindow) clearImageCache() {
	if s.window != nil && s.window.Window() != nil {
		s.window.Window().ClearImageCache()
	}
}

func (s *holidayDecorationWindow) hide() {
	if !s.active {
		return
	}
	// Keep s.started across hide/show cycles so snow continues accumulating while
	// hidden without running animation frames in the background.
	s.active = false
	// The next wake paints an undecorated owner. Even a stationary edge must
	// invalidate its footprint when the accessory presents again.
	s.setLauncherEdge(decoration.LauncherEdge{})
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

	s.preparation = nil
	s.started = time.Time{}
	if s.outer != nil {
		s.outer.close()
		s.outer = nil
		s.active = false
	}
	s.themeSource = nil
	s.setLauncherEdge(decoration.LauncherEdge{})
	if s.scene != nil {
		s.scene.ReleaseImages()
	}
	s.definition, s.scene, s.plan = nil, nil, nil
	if s.window == nil {
		return
	}
	s.hide()
	s.clearImageCache()
	_ = s.window.Close()
}

func (a *App) stopDecorationTimer() {
	if a.decorationTimer != nil {
		a.decorationTimer.Stop()
		a.decorationTimer = nil
	}
}

// The two surfaces share the theme playback. Seasonal placements already use
// density-scaled logical units and the actual cropped accessory height.
func (s *holidayDecorationWindow) draw(list *ui.DisplayList, frame ui.FrameInfo) {
	list.Clear(ui.Color{})
	m := s.motion
	if !s.active || s.window == nil || m == nil || m.stopped || m.waitingForWake {
		return
	}
	if s.scene == nil {
		s.drawOuterHeader(list, frame)
		return
	}
	list.RasterScale = frame.Scale
	dark := s.isDarkTheme != nil && s.isDarkTheme()
	if job := s.preparation; job != nil {
		req := decoration.PrepareRequest{Width: frame.Size.Width, Scale: frame.Scale, Density: s.density, CornerRadius: s.radius, DarkTheme: dark}
		if job.request == req {
			// Preserve JustOpened and the first visible delta until the
			// prepared artwork can actually be sampled.
			job.needsPaint = true
			return
		}
		// The accessory may open on a different display from its owner.
		s.preparation = nil
	}
	now := m.now()
	var elapsed, delta time.Duration
	if !s.started.IsZero() {
		elapsed = now.Sub(s.started)
	}
	if !s.lastFrame.IsZero() {
		delta = now.Sub(s.lastFrame)
	}
	edge := s.scene.Update(decoration.Frame{
		FrameInfo:      frame,
		Now:            now,
		Elapsed:        elapsed,
		Density:        s.density,
		CornerRadius:   s.radius,
		LauncherHeight: s.ownerHeight,
		VisibleDelta:   delta,
		JustOpened:     s.opening,
		QueryActive:    s.isQueryActive != nil && s.isQueryActive(),
		DarkTheme:      dark,
		ReducedMotion:  m.reduced,
		Translate:      s.translate,
		MeasureText:    s.measureText,
	})
	s.lastFrame, s.opening = now, false
	s.setLauncherEdge(edge)
	// A new playback on wake must use the same elapsed time as accumulation.
	if !m.exterior.active {
		m.exterior.start = s.started
	}
	m.exterior.paintAt(now, list, ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height}, 0)
}

// Preserve the launcher-side edge's original z-order and exact invalidation
// bounds. Sampling the foreground must never advance the accessory clock.
func (s *holidayDecorationWindow) paintForeground(list *ui.DisplayList, frame ui.FrameInfo) {
	if s.scene == nil || s.motion == nil || s.motion.stopped || !s.active || s.motion.waitingForWake || s.edge == (decoration.LauncherEdge{}) {
		return
	}
	s.motion.surfaces.Get("App").Overlay(list, ui.Rect{Width: frame.Size.Width, Height: frame.Size.Height}, 0)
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

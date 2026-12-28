package launcher

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"time"
	"weak"

	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"
	"wox/util"
)

// Validate even inactive variants against the actual catalog before installation.
func init() {
	common.RegisterThemeViewValidator(func(data json.RawMessage) error {
		_, err := woxview.ParseDecoration(data)
		return err
	})
}

// The editor, a catalog preview and the launcher can independently resolve
// the same theme. A weak index shares their decoded pixels without pinning
// every package ever previewed. The content key also covers in-place updates.
var packagedThemeSurfaces = util.NewHashMap[[32]byte, weak.Pointer[component.ThemeSurfaceSet]]()

func loadThemeSurfaces(definitions common.ThemeSurfaces, assets map[string][]byte) *component.ThemeSurfaceSet {
	if !definitions.HasViews() {
		return component.LoadThemeSurfaces(definitions, assets)
	}
	if len(assets) == 0 {
		set := component.LoadThemeSurfaces(definitions, nil)
		set.Preview = themeMotionPreview
		return set
	}
	digests := make(map[string][32]byte, len(assets))
	for path, data := range assets {
		digests[path] = sha256.Sum256(data)
	}
	h := sha256.New()
	err := json.NewEncoder(h).Encode(struct {
		Surfaces common.ThemeSurfaces
		Images   map[string][32]byte
	}{definitions, digests})
	if err != nil {
		return nil
	}
	var key [32]byte
	h.Sum(key[:0])
	if existing, ok := packagedThemeSurfaces.Load(key); ok {
		if set := existing.Value(); set != nil {
			return set
		}
	}
	// Decode outside the lock, then publish only one immutable set.
	set := component.LoadThemeSurfaces(definitions, assets)
	set.Preview = themeMotionPreview
	result := set
	packagedThemeSurfaces.Compute(key, func(value weak.Pointer[component.ThemeSurfaceSet], _ bool) (weak.Pointer[component.ThemeSurfaceSet], bool) {
		if current := value.Value(); current != nil {
			result = current
			return value, true
		}
		return weak.Make(set), true
	})
	if result == set {
		runtime.AddCleanup(set, forgetThemeSurfaces, key)
	}
	return result
}

func forgetThemeSurfaces(key [32]byte) {
	packagedThemeSurfaces.Compute(key, func(value weak.Pointer[component.ThemeSurfaceSet], _ bool) (weak.Pointer[component.ThemeSurfaceSet], bool) {
		return value, value.Value() != nil
	})
}

const themeFrameInterval = time.Second / 60

// Only the active palette can carry batched artwork between shows.
// Timers, callbacks and layout state always belong to a single playback.
type themeMotionPlan struct {
	source      *component.ThemeSurfaceSet
	layers      map[*common.ThemeViewLayer]motionDocuments
	warmPainter *woxview.DecorationPainter
}

func (p *themeMotionPlan) releaseWarmPainter() {
	if p != nil && p.warmPainter != nil {
		p.warmPainter.Close()
		p.warmPainter = nil
	}
}

type motionDocuments struct {
	steady, show, clear *woxview.Decoration
	intervals           []motionInterval
}

// Parse at theme installation, before the launcher is asked to show. The
// catalog has already validated these documents, including inactive triggers.
func prepareThemeMotion(set *component.ThemeSurfaceSet) *themeMotionPlan {
	if !set.UsesWoxView() {
		return nil
	}
	plan := &themeMotionPlan{source: set, layers: make(map[*common.ThemeViewLayer]motionDocuments)}
	for _, surface := range set.Views {
		if surface == nil || surface.WoxView == nil {
			continue
		}
		v := surface.WoxView
		plan.prepare(v.Background)
		plan.prepare(v.Foreground)
		if v.TopDecoration != nil {
			plan.prepare(&v.TopDecoration.ThemeViewLayer)
		}
	}
	return plan
}

func (p *themeMotionPlan) prepare(def *common.ThemeViewLayer) {
	if def == nil {
		return
	}
	var docs motionDocuments
	if def.View != nil {
		docs.steady, _ = woxview.ParseDecoration(def.View)
	}
	if tr := def.Triggers; tr != nil {
		if tr.OnShow != nil {
			docs.show, _ = woxview.ParseDecoration(tr.OnShow)
		}
		if tr.OnClear != nil {
			docs.clear, _ = woxview.ParseDecoration(tr.OnClear)
		}
		for _, spec := range tr.OnInterval {
			view, _ := woxview.ParseDecoration(spec.View)
			docs.intervals = append(docs.intervals, motionInterval{spec: spec, view: view})
		}
	}
	p.layers[def] = docs
}

// Each mounted launcher or preview has independent clocks. Surface callbacks
// are stable so cached row boundaries never capture a query snapshot.
type themeMotion struct {
	source, surfaces                              *component.ThemeSurfaceSet
	painter                                       *woxview.DecorationPainter
	controls                                      component.ControlTheme
	main, accessory, renewal                      motionClock
	layers                                        []*motionLayer
	top                                           *motionLayer
	height                                        float32
	reduced, searching, initial, opening, stopped bool
	waitingForWake                                bool
	prepared                                      bool
	afterFrame                                    uint64 // Fixed before publishing the playback to the renderer.
	selected                                      string
	samplesBackdrop                               bool
	allowPlanes                                   bool
	borders                                       motionBorders
}

// motionClock coalesces all deadlines in one window. A callback queued on the
// UI thread before hide/replacement is harmless after the timer is revoked.
type motionClock struct {
	timer      *time.Timer
	due, tick  time.Time
	damage     ui.Rect
	invalidate func(ui.Rect)
}

func (c *motionClock) stop() {
	if c.timer != nil {
		c.timer.Stop()
	}
	*c = motionClock{}
}

// Layers can mount midway through a cycle, for example when typing replaces
// the active row. Join the window's next tick instead of starting another
// series of full-window repaints a few milliseconds apart.
func (c *motionClock) nextTick(now time.Time) time.Time {
	remaining := c.tick.Sub(now)
	switch {
	case remaining > 0 && remaining <= themeFrameInterval:
		return c.tick
	case remaining <= 0 && remaining >= -themeFrameInterval/4:
		// Absorb normal timer jitter instead of adding it to every period.
		c.tick = c.tick.Add(themeFrameInterval)
	default:
		// A stalled window must not replay missed frames in a burst.
		c.tick = now.Add(themeFrameInterval)
	}
	return c.tick
}

func (c *motionClock) request(due time.Time, bounds ui.Rect) {
	if c.invalidate == nil || due.IsZero() {
		return
	}
	if c.timer != nil {
		old := c.damage
		left, top := min(old.X, bounds.X), min(old.Y, bounds.Y)
		c.damage = ui.Rect{X: left, Y: top, Width: max(old.X+old.Width, bounds.X+bounds.Width) - left, Height: max(old.Y+old.Height, bounds.Y+bounds.Height) - top}
		if !due.Before(c.due) {
			return
		}
		c.timer.Stop()
	} else {
		c.damage = bounds
	}
	c.due = due
	var timer *time.Timer
	timer = time.AfterFunc(max(time.Millisecond, time.Until(due)), func() {
		_ = ui.Post(func() {
			if c.timer != timer {
				return
			}
			c.timer = nil
			c.invalidate(c.damage)
		})
	})
	c.timer = timer
}

// Continuous playback and the transient tree have separate time origins.
// Opacity belongs to the layer and can settle while the drawing itself is paused.
type motionLayer struct {
	owner                            *themeMotion
	region                           common.ThemeRegion
	def                              *common.ThemeViewLayer
	steady, show, clear, event       *woxview.Decoration
	intervals                        []motionInterval
	placement                        eventPlacement
	start, pausedAt, eventAt, fadeAt time.Time
	elapsed, triggerElapsed, fade    time.Duration
	next, triggerNext, fadeNext      time.Time
	opacity, from, to                float32
	paused, active, inactive         bool
	translated, composed, underlay   bool
}

func newThemeMotion(set *component.ThemeSurfaceSet, opening, reduced bool, invalidate func(ui.Rect)) *themeMotion {
	return prepareThemeMotion(set).mount(opening, reduced, invalidate)
}

// Bind fresh callbacks to each session. Cached widget boundaries from an
// earlier show must never advance a new session's animation clocks.
func (p *themeMotionPlan) mount(opening, reduced bool, invalidate func(ui.Rect)) *themeMotion {
	set := p.source
	copySet := *set
	copySet.Items = make(map[string]*widget.ImageSurface, len(set.Items))
	copySet.Preview = nil
	painter := p.warmPainter
	p.warmPainter = nil
	if painter == nil {
		painter = woxview.NewDecorationPainter(set.Assets, set.Budget)
	}
	m := &themeMotion{source: set, surfaces: &copySet, painter: painter, initial: true, opening: opening, reduced: reduced}
	m.main.invalidate = invalidate
	// The prefetch queue is bounded. Never let map iteration decide which
	// visible surfaces get the first slots.
	for _, region := range common.ThemeRegions() {
		name := string(region)
		surface := set.Items[name]
		if surface == nil {
			continue
		}
		v := set.Views[name].WoxView
		if v == nil {
			copySet.Items[name] = surface
			continue
		}
		local := *surface
		inactive := widget.ImageSurface{}
		if v.Background != nil {
			layer := p.newLayer(m, region, v.Background)
			// A new selection reuses the recorded scene with a fresh start
			// time. The renderer keeps partially clipped rows on the host.
			layer.underlay = region == common.ThemeRegionApp || region == common.ThemeRegionQueryBox || region == common.ThemeRegionResultItemActive || region == common.ThemeRegionToolbar
			// Moving a static window fill can block a toolbar overlay. Only
			// do it when it can also free an animated selection from host paint.
			if region == common.ThemeRegionApp && !layer.steady.CanCompose() {
				row := set.Views["ResultItemActive"]
				layer.underlay = row != nil && row.WoxView != nil && p.layers[row.WoxView.Background].steady.CanCompose()
			}
			local.Underlay = layer.paint
			if region == common.ThemeRegionResultItemActive {
				inactive.Underlay = layer.inactivePaint(false)
			}
		}
		if v.Foreground != nil {
			layer := p.newLayer(m, region, v.Foreground)
			local.Overlay = layer.paint
			if region == common.ThemeRegionResultItemActive {
				inactive.Overlay = layer.inactivePaint(true)
			}
		}
		if inactive.Underlay != nil || inactive.Overlay != nil {
			copySet.InactiveResult = &inactive
		}
		if v.TopDecoration != nil {
			m.top = p.newLayer(m, region, &v.TopDecoration.ThemeViewLayer)
			m.height = float32(v.TopDecoration.Height)
			if opening && !reduced {
				m.top.event = m.top.show
			}
		}
		copySet.Items[name] = &local
	}
	return m
}

// Interval deadlines are mutable, even when their documents are shared.
func (p *themeMotionPlan) newLayer(m *themeMotion, region common.ThemeRegion, def *common.ThemeViewLayer) *motionLayer {
	docs := p.layers[def]
	l := &motionLayer{owner: m, region: region, def: def, steady: docs.steady, show: docs.show, clear: docs.clear}
	if !m.reduced {
		l.intervals = slices.Clone(docs.intervals)
	}
	m.layers = append(m.layers, l)
	return l
}

func (m *themeMotion) stop() {
	if m == nil || m.stopped {
		return
	}
	m.stopped = true
	m.painter.Close()
	m.main.stop()
	m.accessory.stop()
	m.renewal.stop()
}

// State is sampled after the editor transaction, so IME commit cannot generate
// a spurious clear between the composition and its committed text.
func (m *themeMotion) update(now time.Time, text, composition, selected string, controls component.ControlTheme, samplesBackdrop bool) bool {
	searching := text != "" || composition != ""
	changed := !m.initial && searching != m.searching
	m.searching, m.controls, m.samplesBackdrop = searching, controls, samplesBackdrop
	for _, l := range m.layers {
		if l.region == common.ThemeRegionResultItemActive && m.selected != selected {
			l.reset()
		}
		if m.initial && m.opening && !m.reduced && l != m.top {
			l.event = l.show
		}
		if changed {
			if !searching && !m.reduced && l.clear != nil && (l.active || l == m.top) {
				l.beginEvent(l.clear, eventPlacement{})
			}
			if l.active && l.def.States != nil && !l.inactive {
				l.transition(now)
			}
		}
	}
	m.selected = selected
	m.initial = false
	return changed
}

func (l *motionLayer) hasContent() bool {
	return l != nil && (l.steady != nil || l.event != nil || len(l.intervals) > 0)
}

func (l *motionLayer) reset() {
	l.leaveSpritePlane()
	l.endEvent()
	for i := range l.intervals {
		l.intervals[i].due = time.Time{}
	}
	*l = motionLayer{owner: l.owner, region: l.region, def: l.def, underlay: l.underlay, steady: l.steady, show: l.show, clear: l.clear, intervals: l.intervals}
}

func (l *motionLayer) transition(now time.Time) {
	var state *common.ThemeViewState
	if states := l.def.States; states != nil {
		state = states.Idle
		if l.inactive && states.Inactive != nil {
			state = states.Inactive
		} else if l.owner.searching {
			state = states.Searching
		}
	}
	l.to, l.paused, l.fade = 1, false, 0
	if state != nil {
		if state.Opacity != nil {
			l.to = *state.Opacity
		}
		l.paused = state.Paused
		l.fade = time.Duration(state.TransitionMs) * time.Millisecond
	}
	if l.owner.reduced || !l.active || l.opacity == l.to {
		l.fade = 0
	}
	l.fadeAt, l.from, l.fadeNext = now, l.opacity, time.Time{}
	if l.fade == 0 {
		l.opacity = l.to
	}
	if !l.pausedAt.IsZero() && !l.paused {
		l.start = now.Add(-l.elapsed)
		l.next = time.Time{}
		l.pausedAt = time.Time{}
	}
	if l.paused && l.fade == 0 && l.pausedAt.IsZero() {
		// A compositor can advance for seconds without a host paint.
		if l == l.owner.top || l.composed || l.translated {
			l.elapsed = now.Sub(l.start)
		}
		l.pausedAt = now
	}
}

// Both planes share one renewal. Detaching the last one also revokes a
// callback already queued for the UI thread.
func (l *motionLayer) leaveSpritePlane() {
	if !l.translated {
		return
	}
	l.translated = false
	for _, other := range l.owner.layers {
		if other.translated {
			return
		}
	}
	l.owner.renewal.stop()
}

// A regular frame, including a caret blink, already refreshes both planes.
// Postpone only the compositor deadline, leaving short effects untouched.
func (m *themeMotion) renewTranslation(now time.Time, r ui.Rect) {
	if m.renewal.timer != nil && m.renewal.due.After(now.Add(500*time.Millisecond)) {
		return
	}
	m.renewal.stop()
	m.renewal.invalidate = m.main.invalidate
	m.renewal.request(now.Add(550*time.Millisecond), r)
}

// Borders are drawn after the content. A native overlay must not cover an
// opaque stroke or remove pixels that should show through a translucent one.
type motionBorders struct {
	window                     ui.Size
	outline, divider           float32
	outlineAlpha, dividerAlpha uint8
}

// Resolve the same logical dimensions as LauncherView and LauncherToolbarView.
func (m *themeMotion) configurePlanes(size ui.Size, palette *uiPalette, obstructed bool) {
	surface := m.surfaces.Get("App")
	m.allowPlanes = !obstructed && (surface == nil || surface.InnerShadow == nil)
	m.borders = motionBorders{window: size, divider: palette.toolbarBorderWidth, dividerAlpha: palette.toolbarBorder.A}
	if palette.AppBorderWidth != nil && palette.AppBorderColor != nil && palette.AppBorderColor.A > 0 {
		m.borders.outline = min(float32(*palette.AppBorderWidth), min(size.Width, size.Height)/2)
		m.borders.outlineAlpha = palette.AppBorderColor.A
	}
}

// Intersect the measured gap with the inside of the actual window outline.
// Content insets can already have moved the entire toolbar clear of it.
func (b motionBorders) toolbarGap(r ui.Rect) (ui.Rect, bool) {
	if b.divider > 0 && b.dividerAlpha > 0 {
		if b.dividerAlpha < 255 {
			return ui.Rect{}, false
		}
		r.Y += b.divider
		r.Height -= b.divider
	}
	if b.outline > 0 {
		left, top := max(r.X, b.outline), max(r.Y, b.outline)
		right, bottom := min(r.X+r.Width, b.window.Width-b.outline), min(r.Y+r.Height, b.window.Height-b.outline)
		if b.outlineAlpha < 255 && (left != r.X || top != r.Y || right != r.X+r.Width || bottom != r.Y+r.Height) {
			return ui.Rect{}, false
		}
		r = ui.Rect{X: left, Y: top, Width: right - left, Height: bottom - top}
	}
	return r, r.Width > 0 && r.Height > 0
}

// A floating panel can sample the entire backdrop, including the base fill
// that would otherwise move into the background sprite plane.
func (l *motionLayer) spritePlane() (ui.SpritePlane, bool) {
	m := l.owner
	if !m.allowPlanes || l.region != common.ThemeRegionApp || l == m.top {
		return 0, false
	}
	if l.def == m.source.Views["App"].WoxView.Foreground {
		return ui.SpriteAboveContent, m.borders.outline == 0 || m.borders.outlineAlpha == 255
	}
	return ui.SpriteBehindContent, !m.samplesBackdrop
}

// Only the outside edges of the window paint order can move independently.
func (l *motionLayer) drawSprites(now time.Time, props woxview.BuildProps, list *ui.DisplayList, r ui.Rect, radius float32, frozen bool) bool {
	m := l.owner
	if l.opacity == 0 || l.event != nil || !list.SupportsSpritePlane(r) || l.fade != 0 && !list.SupportsStationarySprites() {
		return false
	}
	plane, ok := l.spritePlane()
	if !ok {
		return false
	}
	segment := ui.SpriteTranslation{Plane: plane, Radius: radius, SampledAt: now}
	elapsed := l.elapsed
	// Paused is the target state. Translation continues until the fade
	// actually reaches that state, including when it is interrupted.
	if !frozen {
		segment.Duration = 750 * time.Millisecond
		elapsed = now.Sub(l.start)
	}
	if plane == ui.SpriteAboveContent {
		segment.Inset = m.borders.outline
	}
	return m.painter.TrySpritePlane(l.steady, props, list, r, elapsed, l.opacity, segment)
}

// A blurred toolbar samples its backdrop in the raster plane. The measured
// gap between controls can move independently when no artwork crosses it.
func (l *motionLayer) composeToolbarGap(props woxview.BuildProps, list *ui.DisplayList, r ui.Rect) bool {
	if l.region != common.ThemeRegionToolbar || l.def.MinFreeWidth == 0 || l.event != nil {
		return false
	}
	m := l.owner
	toolbar := m.surfaces.Get("Toolbar")
	app := m.surfaces.Get("App")
	if toolbar == nil || l.underlay && toolbar.Overlay != nil || toolbar.Frame != nil || len(toolbar.Decorations) != 0 || toolbar.InnerShadow != nil ||
		app != nil && (app.Overlay != nil || app.Frame != nil) {
		return false
	}
	visible, ok := m.borders.toolbarGap(r)
	return ok && m.painter.TryComposeOverlay(l.steady, props, list, r, visible, l.opacity, l.start)
}

// Keep the authored timing of slow sprites when another layer or the caret
// repaints sooner. All active timelines follow elapsed wall time.
func (l *motionLayer) paintAt(now time.Time, list *ui.DisplayList, r ui.Rect, radius float32) {
	m := l.owner
	if m.stopped {
		return
	}
	// A crowded surface unmounts its decoration. Do not wake the window or
	// replay a pending clear event when space returns.
	if r.Width < float32(l.def.MinFreeWidth) {
		if l.active || l.event != nil {
			l.reset()
		}
		return
	}
	clock := &m.main
	if l == m.top {
		clock = &m.accessory
	}
	if !l.active {
		l.start = now
		l.transition(now)
		l.active = true
	}
	if l.fade > 0 && !now.Before(l.fadeNext) {
		progress := min(1, float32(now.Sub(l.fadeAt))/float32(l.fade))
		l.opacity = l.from + (l.to-l.from)*progress
		if progress >= 1 {
			l.fade = 0
			l.opacity = l.to
		} else {
			l.fadeNext = clock.nextTick(now)
			if end := l.fadeAt.Add(l.fade); end.Before(l.fadeNext) {
				l.fadeNext = end
			}
		}
	}
	if l.fade != 0 {
		clock.request(l.fadeNext, r)
	}
	if l.event != nil && !l.eventAt.IsZero() && now.Sub(l.eventAt) >= l.event.Duration {
		l.endEvent()
	}
	if len(l.intervals) > 0 {
		if due := l.advanceIntervals(now); !due.IsZero() {
			// Let any earlier frame request arm the shared timer first.
			defer clock.request(due, r)
		}
	}
	if l.event != nil && l.eventAt.IsZero() {
		l.eventAt = now
	}
	if l.steady == nil && l.event == nil {
		return
	}
	list.PushClipRoundedRect(r, radius)
	defer list.PopClipRect()
	props := m.drawingProps(l, list.RasterScale)
	if l.steady != nil {
		static := l.steady.StationaryParticles()
		frozen := m.reduced || static || l.paused && (l.fade == 0 || !l.pausedAt.IsZero())
		translated := !frozen && l.drawSprites(now, props, list, r, radius, false)
		if l.translated != translated {
			l.next = time.Time{}
			if translated {
				l.translated = true
			} else {
				l.leaveSpritePlane()
			}
		}
		if translated {
			l.elapsed = now.Sub(l.start)
			m.renewTranslation(now, r)
			return
		}
		if l.pausedAt.IsZero() {
			if !now.Before(l.next) {
				l.elapsed = now.Sub(l.start)
			}
			if frozen {
				l.pausedAt = now
			}
		}
		if m.reduced || static {
			l.elapsed = 0
		}
		// Freeze only after the fade has sampled its last frame. The retained
		// field has no active translation and never arms the renewal timer.
		if frozen && l.drawSprites(now, props, list, r, radius, true) {
			return
		}
		// A native backdrop advances independently of any event above it.
		l.composed = false
		if !frozen && l.fade == 0 && l.opacity > 0 {
			if l == m.top && l.opacity == 1 {
				l.composed = m.painter.TryCompose(l.steady, props, list, r, l.start)
			} else if m.allowPlanes {
				// Keep opaque fills below the raster when possible. A prior
				// underlay (e.g. a repeated background) rules out a front plane.
				if l.underlay && !m.samplesBackdrop {
					l.composed = m.painter.TryComposeUnderlay(l.steady, props, list, r, radius, l.opacity, l.start)
				}
				if !l.composed {
					l.composed = l.composeToolbarGap(props, list, r)
				}
			}
		}
		if l.composed {
			l.next = time.Time{}
		} else if l.opacity > 0 {
			wait := m.painter.Paint(l.steady, props, list, r, l.elapsed, themeFrameInterval, l.opacity)
			if wait > 0 && !frozen {
				if !now.Before(l.next) {
					if wait == themeFrameInterval {
						l.next = clock.nextTick(now)
					} else {
						// Sprite steps and final samples have their own exact deadlines.
						l.next = now.Add(wait)
					}
				}
				clock.request(l.next, r)
			}
		}
	}
	if event := l.event; event != nil {
		bounds, fits := l.placement.bounds(r)
		if !fits {
			// A resize can also make a running event too large. Skip the
			// remainder and keep the next deadline without animating offscreen.
			l.endEvent()
			for i := range l.intervals {
				clock.request(l.intervals[i].due, r)
			}
			return
		}
		if l.placement.spec != nil {
			list.PushClipRect(bounds)
			defer list.PopClipRect()
			if l.placement.flip {
				list.PushTransform(ui.ScaleTransform(-1, 1).Then(ui.TranslationTransform(2*bounds.X+bounds.Width, 0)))
				defer list.PopTransform()
			}
		}
		// A short overlay need only wake the host at expiry. A mirrored
		// placement or a raster backdrop still needs regular sampling.
		end := l.eventAt.Add(event.Duration)
		if l == m.top && m.painter.TryCompose(event, props, list, bounds, l.eventAt) {
			l.triggerNext = time.Time{}
			clock.request(end, r)
			return
		}
		if !now.Before(l.triggerNext) {
			l.triggerElapsed = now.Sub(l.eventAt)
			l.triggerNext = clock.nextTick(now)
			if end.Before(l.triggerNext) {
				l.triggerNext = end
			}
		}
		m.painter.Paint(event, props, list, bounds, l.triggerElapsed, themeFrameInterval, 1)
		clock.request(l.triggerNext, r)
	}
}

// Switching focus keeps the selected row's clock and interval deadlines.
func (l *motionLayer) paintFocus(now time.Time, inactive bool, list *ui.DisplayList, r ui.Rect, radius float32) {
	if l.inactive != inactive {
		l.inactive = inactive
		if l.active {
			l.transition(now)
		}
	}
	l.paintAt(now, list, r, radius)
}

func (l *motionLayer) paint(list *ui.DisplayList, r ui.Rect, radius float32) {
	l.paintFocus(time.Now(), false, list, r, radius)
}

// Without an override, keep the historical dimmed background and hide
// the foreground. An explicit state gives each layer its own transition.
func (l *motionLayer) inactivePaint(foreground bool) widget.SurfacePaint {
	if l.def.States != nil && l.def.States.Inactive != nil {
		return func(list *ui.DisplayList, r ui.Rect, radius float32) { l.paintFocus(time.Now(), true, list, r, radius) }
	}
	if foreground {
		return nil
	}
	return func(list *ui.DisplayList, r ui.Rect, radius float32) {
		const opacity = .55
		list.BeginOpacity(r, opacity)
		l.paint(list, r, radius)
		list.EndOpacity(r, opacity)
	}
}

// Undecorated wake frames must not consume OnShow. Once the decorated
// launcher has painted, only the top accessory may still be pending.
func (m *themeMotion) finishOpening() {
	if m == nil || !m.opening || m.initial {
		return
	}
	m.opening = false
	for _, l := range m.layers {
		if !l.active && l != m.top {
			l.event = nil
		}
	}
}

// The undecorated wake frame and subsequent playback share the same surface
// visibility rules. Width is logical, scale converts it to display pixels.
type motionLayout struct {
	query, toolbar, fullscreen, top bool
	width, scale                    float32
}

// Keep visibility independent of the chosen rendering path.
func (layout motionLayout) visible(l *motionLayer, snapshot *viewSnapshot) bool {
	switch l.region {
	case common.ThemeRegionApp:
		if l == l.owner.top {
			return layout.top
		}
		return !layout.fullscreen || l.def == l.owner.source.Views["App"].WoxView.Background
	case common.ThemeRegionToolbar:
		return layout.toolbar
	case common.ThemeRegionQueryBox:
		return layout.query
	case common.ThemeRegionResultItemActive:
		return !layout.fullscreen && !snapshot.show.HideResults && snapshot.selected >= 0 && snapshot.selected < len(snapshot.results)
	case common.ThemeRegionActionContainer:
		return snapshot.actionPanel && snapshot.form == nil
	case common.ThemeRegionPreview:
		return snapshot.visiblePreviewResult() != nil
	}
	return false
}

// An interval can start during paint, after the background has been drawn.
func (l *motionLayer) samplesBackdrop() bool {
	if l.steady.SamplesBackdrop() || l.event.SamplesBackdrop() {
		return true
	}
	for _, interval := range l.intervals {
		if interval.view.SamplesBackdrop() {
			return true
		}
	}
	return false
}

// The live palette is copied before installing session-specific playback.
func (a *App) bindThemeMotion(snapshot *viewSnapshot, layout motionLayout) {
	m := a.motion
	if m == nil || m.source != snapshot.palette.Surfaces {
		return
	}
	if m.waitingForWake {
		if !m.prepared && layout.scale > 0 {
			m.prepared = true
			if !artworkMemoryPressure() {
				m.painter.PrepareDrawings(m.drawingSources(snapshot, layout)...)
			}
		}
		return
	}
	selected := ""
	if snapshot.selected >= 0 && snapshot.selected < len(snapshot.results) {
		selected = snapshot.resultsQueryID + "/" + snapshot.results[snapshot.selected].ID
	}
	controls := snapshot.palette.componentTheme().Controls
	controls.DensityScale = snapshot.densityMetrics.scale
	// Tone adjustments read the same backdrop as blur, even at zero sigma.
	material := snapshot.palette.toolbarMaterial.Resolved()
	samples := layout.toolbar && snapshot.palette.toolbarBackground.A < 255 && (material.Sigma > 0 || material.Brightness != 1 || material.Saturation != 1)
	changed := m.update(time.Now(), snapshot.editing.Text, snapshot.editing.Composition, selected, controls, samples)
	// Hidden surfaces must not replay a stale show/clear when they return.
	for _, layer := range m.layers {
		if layer == m.top {
			continue
		}
		if !layout.visible(layer, snapshot) {
			layer.reset()
		} else if layer.samplesBackdrop() {
			m.samplesBackdrop = true
		}
	}
	snapshot.palette.Surfaces = m.surfaces
	if changed && a.window != nil {
		// Local editor damage alone would miss a one-shot in a distant region.
		_ = a.window.Invalidate()
	}
	if changed && a.isPrimary && m.top != nil {
		if a.decoration.active && a.decoration.window != nil {
			_ = a.decoration.window.Window().Invalidate()
		} else if m.top.event != nil {
			a.syncHolidayDecoration()
		}
	}
}

// Rebuild playback on a new show or a preference change, without retaining
// raster reservations while the window is hidden.
func (a *App) resetThemeMotion(opening bool) {
	a.pendingMotion.Store(nil)
	set := a.appearance.palette.Surfaces
	// Settings refreshes can produce identical standalone definitions. Reuse
	// the current launcher's plan only. Independent previews need their own
	// image budgets, even when they draw exactly the same document.
	if plan := a.motionPlan; plan != nil && plan.source != set && set.UsesWoxView() && !set.UsesImages() && !plan.source.UsesImages() && reflect.DeepEqual(plan.source.Views, set.Views) {
		set = plan.source
		a.appearance.palette.Surfaces = set
	}
	if m := a.motion; !a.visible && m != nil && a.motionPlan != nil && m.source == set && a.motionPlan.source == set && !artworkMemoryPressure() {
		var top *woxview.Decoration
		if m.top != nil {
			top = m.top.steady
		}
		a.motionPlan.warmPainter = m.painter.DetachBatchedArtwork(top)
	}
	a.motion.stop()
	a.motion = nil
	if a.motionPlan == nil || a.motionPlan.source != set {
		a.motionPlan.releaseWarmPainter()
		a.motionPlan = prepareThemeMotion(set)
	}
	if !a.visible || a.motionPlan == nil {
		return
	}
	a.motion = a.motionPlan.mount(opening, ui.PrefersReducedMotion(), func(r ui.Rect) {
		if a.visible && a.window != nil {
			_ = a.window.InvalidateRect(r)
		}
	})
	a.motion.waitingForWake = opening
	a.motion.controls = a.appearance.palette.componentTheme().Controls
	a.motion.controls.DensityScale = a.appearance.densityMetrics.normalized().scale
	a.motion.searching = a.holidayDecorationQueryActive()
}

// Do not spend the bounded wake budget on hidden surfaces or decorations
// that cannot fit even before measuring the controls.
func (m *themeMotion) drawingSources(snapshot *viewSnapshot, layout motionLayout) []woxview.DrawingSource {
	sources := make([]woxview.DrawingSource, 0, len(m.layers))
	for _, l := range m.layers {
		if l.steady == nil || !layout.visible(l, snapshot) || float32(l.def.MinFreeWidth) > layout.width {
			continue
		}
		sources = append(sources, woxview.DrawingSource{Decoration: l.steady, Props: m.drawingProps(l, layout.scale)})
	}
	return sources
}

// The accessory scales its entire scene, including token lengths.
func (m *themeMotion) drawingProps(l *motionLayer, scale float32) woxview.BuildProps {
	props := woxview.BuildProps{Theme: m.controls, DisplayScale: scale}
	if l == m.top && m.controls.DensityScale > 0 {
		props.DisplayScale *= m.controls.DensityScale
		props.Theme.DensityScale = 1
	}
	return props
}

// The render thread can skip or coalesce the first submitted frame. Wait
// for an actual present from this show before giving decorations UI time.
func (a *App) onThemeFramePresented(id uint64, at time.Time) {
	m := a.pendingMotion.Load()
	if m == nil || id <= m.afterFrame || !a.pendingMotion.CompareAndSwap(m, nil) {
		return
	}
	post := a.uiPost
	if post == nil {
		post = ui.Post
	}
	time.AfterFunc(time.Until(at.Add(holidayDecorationShowDelay)), func() {
		_ = post(func() {
			// A hide, replacement or second wake can overtake the callback.
			if a.isDestroyed() || !a.visible || a.motion != m || m.stopped {
				return
			}
			m.waitingForWake = false
			if a.window != nil {
				_ = a.window.Invalidate()
			}
			if a.hasThemeTop() {
				if s := &a.decoration; s.active && s.motion == m && s.window != nil {
					// Linux can reserve the accessory before mapping the owner.
					_ = s.window.Window().Invalidate()
				} else {
					a.syncHolidayDecoration()
				}
			}
		})
	})
}

// A settings preview owns its playback. It never creates a native accessory.
type motionDemoState struct{ motion *themeMotion }

func themeMotionPreview(p component.LauncherDemoProps) widget.Clip {
	return widget.Clip{Width: p.Width, Height: p.Height, Child: widget.Stateful{
		Key: widget.Key(fmt.Sprintf("theme-demo/%p/%s", p.Theme.Surfaces, p.PreviewKey)), Type: (*motionDemoState)(nil), Widget: p,
		CreateState: func() widget.State { return &motionDemoState{} },
	}}
}

func (s *motionDemoState) InitState(ctx widget.StateContext, v any) {
	p := v.(component.LauncherDemoProps)
	s.motion = newThemeMotion(p.Theme.Surfaces, true, ui.PrefersReducedMotion(), func(ui.Rect) { ctx.Invalidate() })
	s.motion.accessory.invalidate = s.motion.main.invalidate
}
func (s *motionDemoState) DidUpdateWidget(widget.StateContext, any, any) {}
func (s *motionDemoState) Dispose()                                      { s.motion.stop() }

func (s *motionDemoState) Build(ctx widget.StateContext, v any) widget.Widget {
	p := v.(component.LauncherDemoProps)
	m := s.motion
	selected := ""
	for i, result := range p.Results {
		if result.Selected {
			selected = fmt.Sprint(i)
			break
		}
	}
	query := p.Query
	if len(p.QueryParts) > 0 {
		query = ""
		for _, part := range p.QueryParts {
			if !part.Caret && part.Text != "" {
				query = part.Text
				break
			}
		}
	}
	m.update(time.Now(), query, "", selected, p.Theme.Controls, false)
	if p.BuildPreview == nil && p.Preview == nil {
		for _, layer := range m.layers {
			if layer.region == common.ThemeRegionPreview {
				layer.reset()
			}
		}
	}
	if p.ActionProgress <= .01 {
		for _, layer := range m.layers {
			if layer.region == common.ThemeRegionActionContainer && layer.active {
				layer.reset()
			}
		}
	}
	p.Theme.Surfaces = m.surfaces
	// Lay out in launcher units. Shrinking the viewport before sampling would
	// discard particles and move fixed-position keyframes out of the preview.
	width, height := p.Width, p.Height
	if width <= 0 || height <= 0 {
		return widget.Container{}
	}
	p.Width = max(width, 750)
	p.Height = height * p.Width / width
	window := component.LauncherDemoWindow(p)
	top := float32(0)
	if m.top != nil && (m.top.steady != nil || !m.reduced) {
		top = m.height
	}
	total := window.Height + top
	scale := min(width/p.Width, height/total)
	children := []widget.StackChild{{Top: top, Child: window}}
	if top > 0 {
		children = append(children, widget.StackChild{Child: widget.Painter{Width: p.Width, Height: top, Paint: func(list *ui.DisplayList, r ui.Rect) { m.top.paint(list, r, 0) }}})
	}
	scene := widget.Stack{Width: p.Width, Height: total, Children: children}
	return widget.Align{Width: width, Height: height, Horizontal: .5, Vertical: .5, Child: widget.Clip{Width: p.Width * scale, Height: total * scale, OverflowX: true, OverflowY: true, Child: widget.Transform{Matrix: ui.ScaleTransform(scale, scale), Child: scene}}}
}

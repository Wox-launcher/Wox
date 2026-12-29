package launcher

import (
	"context"
	"math"
	"math/rand/v2"
	"sort"
	"time"

	"wox/common"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
	"wox/util"
)

// Prepare a private set of target slots. The cached surface set may be
// shared with an editor preview and must never hold live rule state.
func loadProfileSurfaces(t common.Theme) *component.ThemeSurfaceSet {
	if t.V3 == nil || t.V3.Motion == nil || len(t.V3.Motion.Clips) == 0 {
		return loadThemeSurfaces(t.Surfaces, t.AssetFiles)
	}
	return loadMotionSurfaces(t)
}

// Allocate slots even for regions targeted only by a motion clip.
func loadMotionSurfaces(t common.Theme) *component.ThemeSurfaceSet {
	defs := make(common.ThemeSurfaces)
	for k, v := range t.Surfaces {
		defs[k] = v
	}
	for _, clip := range t.V3.Motion.Clips {
		key := string(clip.Region)
		s := common.ThemeSurface{}
		if origin := defs[key]; origin != nil {
			s = *origin
		}
		if s.WoxView == nil {
			s.WoxView = &common.ThemeViewLayers{}
		}
		defs[key] = &s
	}
	set := component.LoadThemeSurfaces(defs, t.AssetFiles, t.V3.Motion)
	set.Motion = t.V3.Motion
	set.Preview = themeMotionPreview
	return set
}

type rulePlayback struct {
	seed   uint64
	start  time.Time
	queued bool
}
type motionDrawing struct {
	curve helixCurve
	clip  common.MotionClip
	motionClipDocuments
}

// The catalog validates every branch before playback. Only immutable
// decorations can cross from the preparation worker to a live drawing.
func (d *motionDrawing) prepare() {
	d.head, _ = woxview.ParseDecoration(d.clip.View)
	if p := d.clip.Path; p != nil {
		if len(p.Body) > 0 {
			d.body, _ = woxview.ParseDecoration(p.Body)
		}
		if len(p.Tail) > 0 {
			d.tail, _ = woxview.ParseDecoration(p.Tail)
		}
	}
}

type activeDrawing struct {
	drawing *motionDrawing
	elapsed int64
}

const motionPrefetchBytes = 64 << 10

// One speculative decode per window. Only the UI thread can publish the
// result into a drawing, and only if playback reaches that clip.
type motionDecode struct {
	target *motionDrawing
	ready  <-chan *motionDrawing
}

type motionSequence struct {
	lookAhead        bool
	pending          *motionDecode
	outer            *motionSequence
	random           *rand.Rand
	events           []common.MotionEvent
	spec             *common.ThemeMotion
	drawings         map[string]*motionDrawing
	runs             []rulePlayback
	active           []activeDrawing
	actions, preview bool
	now              time.Time
	wake             map[common.ThemeRegion]time.Time
}

// Direct show and selection clips are on the launcher's first-frame path.
// Share those across mounts, but leave choices, delays and optional surfaces
// to the playback that knows which branches are actually visible.
func prepareMotionClips(spec *common.ThemeMotion) map[string]motionClipDocuments {
	prepared := make(map[string]motionClipDocuments)
	for _, rule := range spec.Rules {
		name := rule.Run.Play
		clip, ok := spec.Clips[name]
		if !ok || clip.Layer == common.MotionOuter || clip.Path != nil && clip.Path.Size == 0 {
			continue
		}
		onShow := rule.On == common.MotionShow && clip.Region == common.ThemeRegionApp
		onSelect := rule.On == common.MotionSelect && clip.Region == common.ThemeRegionResultItemActive
		if !onShow && !onSelect {
			continue
		}
		if _, found := prepared[name]; !found {
			d := motionDrawing{clip: clip}
			d.prepare()
			prepared[name] = d.motionClipDocuments
		}
	}
	return prepared
}

// Each presentation, including a settings preview, owns an independent clock.
func (m *themeMotion) mountSequence(prepared map[string]motionClipDocuments) {
	spec := m.source.Motion
	if spec == nil && !m.reduced {
		for _, l := range m.layers {
			if l.def.Triggers != nil && len(l.def.Triggers.Animations) > 0 {
				spec = &common.ThemeMotion{}
				break
			}
		}
	}
	if spec == nil || m.reduced {
		return
	}
	seq := &motionSequence{spec: spec, runs: make([]rulePlayback, len(spec.Rules)), drawings: map[string]*motionDrawing{}}
	m.sequence = seq
	seq.wake = make(map[common.ThemeRegion]time.Time)
	targets := map[common.ThemeRegion]bool{}
	for name, clip := range spec.Clips {
		if clip.Path != nil && clip.Path.Size == 0 {
			continue
		}
		d := &motionDrawing{clip: clip}
		if docs, ok := prepared[name]; ok {
			d.motionClipDocuments = docs
		}
		// Offline previews sample arbitrary timestamps synchronously.
		prefetch := d.head == nil && m.main.invalidate != nil && len(clip.View) >= motionPrefetchBytes
		if clip.Layer == common.MotionOuter {
			// Accessory windows repaint independently. Advance their rules only
			// on exterior paints, using the same event origins as the launcher.
			if seq.outer == nil {
				seq.outer = &motionSequence{spec: spec, runs: make([]rulePlayback, len(spec.Rules)), drawings: map[string]*motionDrawing{}, wake: map[common.ThemeRegion]time.Time{common.ThemeRegionApp: {}}}
			}
			seq.outer.drawings[name] = d
			seq.outer.lookAhead = seq.outer.lookAhead || prefetch
			continue
		}
		seq.drawings[name] = d
		seq.lookAhead = seq.lookAhead || prefetch
		targets[clip.Region] = true
	}
	for region := range targets {
		seq.wake[region] = time.Time{}
		surface := *m.surfaces.Items[string(region)]
		under, over := surface.Underlay, surface.Overlay
		surface.Underlay = func(list *ui.DisplayList, r ui.Rect, radius float32) {
			if under != nil {
				under(list, r, radius)
			}
			m.paintSequence(list, r, radius, region, common.MotionBelow)
		}
		surface.Overlay = func(list *ui.DisplayList, r ui.Rect, radius float32) {
			if over != nil {
				over(list, r, radius)
			}
			m.paintSequence(list, r, radius, region, common.MotionAbove)
		}
		m.surfaces.Items[string(region)] = &surface
	}
}

// Interrupts are scoped to a rule. A queued update consumes only one slot.
func (q *motionSequence) fire(event common.MotionEvent, now time.Time) {
	q.events = append(q.events, event)
	seed := uint64(0)
	if q.random != nil {
		seed = q.random.Uint64()
	} else {
		seed = rand.Uint64()
	}
	q.startRules(event, now, seed)
	if q.outer != nil {
		q.outer.startRules(event, now, seed)
	}
}

// Use one seed for both windows so a choice never launches two siblings.
func (q *motionSequence) startRules(event common.MotionEvent, now time.Time, seed uint64) {
	for i, rule := range q.spec.Rules {
		if rule.On != event {
			continue
		}
		state := &q.runs[i]
		if !state.start.IsZero() && (rule.Run.Duration < 0 || now.Sub(state.start).Milliseconds() < rule.Run.Duration) {
			switch rule.Interrupt {
			case common.MotionIgnore, common.MotionContinue:
				continue
			case common.MotionQueueLatest:
				state.queued = true
				continue
			}
		}
		*state = rulePlayback{start: now, seed: common.MotionSeed(seed, int64(i))}
	}
}

// Sample once per frame. The actual painters request their own damage so
// clipped, unmounted and hidden targets never drive the window clock.
func (m *themeMotion) advanceSequence(now time.Time, selected string, search, actions, preview bool) {
	q := m.sequence
	if q == nil {
		return
	}
	q.events = q.events[:0]
	q.random = m.random
	if m.initial && m.opening {
		q.fire(common.MotionShow, now)
	}
	if !m.initial && search != m.searching {
		if search {
			q.fire(common.MotionSearch, now)
		} else {
			q.fire(common.MotionClear, now)
		}
	}
	if selected != m.selected {
		if selected != "" {
			q.fire(common.MotionSelect, now)
		} else {
			q.fire(common.MotionDeselect, now)
		}
	}
	if q.actions != actions {
		if actions {
			q.fire(common.MotionActionsOpen, now)
		} else {
			q.fire(common.MotionActionsClose, now)
		}
	}
	if q.preview != preview {
		if preview {
			q.fire(common.MotionPreviewOpen, now)
		} else {
			q.fire(common.MotionPreviewClose, now)
		}
	}
	q.actions, q.preview = actions, preview
	q.sample(now, selected, search, actions, preview)
}

// A choice can end in an idle branch. Only consider drawings that the
// same seed will actually play in this region at the predicted time.
func (q *motionSequence) upcomingClip(run *common.MotionStep, at int64, seed uint64, region common.ThemeRegion) *motionDrawing {
	var candidate *motionDrawing
	run.SampleSeeded(at, seed, func(name string, _ int64) {
		d := q.drawings[name]
		if candidate == nil && d != nil && d.clip.Region == region && d.head == nil && len(d.clip.View) >= motionPrefetchBytes {
			candidate = d
		}
	})
	return candidate
}

// Keep one worker even when a selection change interrupts playback. Drop
// its obsolete result before starting a different decode.
func (q *motionSequence) prefetch(next *motionDrawing) {
	if q.pending != nil {
		if q.pending.target == next {
			return
		}
		select {
		case <-q.pending.ready:
			q.pending = nil
		default:
			return
		}
	}
	if next == nil || next.head != nil {
		return
	}
	// Never retain the window or block the worker if the session ends.
	clip := next.clip
	ready := make(chan *motionDrawing, 1)
	q.pending = &motionDecode{target: next, ready: ready}
	util.Go(context.Background(), "prepare motion clip", func() {
		defer close(ready)
		result := &motionDrawing{clip: clip}
		result.prepare()
		ready <- result
	})
}

// Only a pending decode can defer the pose. Immediate clips and offline
// previews must still be ready in the same call.
func (q *motionSequence) prepareActive(d *motionDrawing) bool {
	if q.pending == nil || q.pending.target != d {
		d.prepare()
		return true
	}
	select {
	case result := <-q.pending.ready:
		q.pending = nil
		if result != nil {
			d.motionClipDocuments = result.motionClipDocuments
		}
		return true
	default:
		return false
	}
}

// Compute only the active views and the next useful deadline in this window.
func (q *motionSequence) sample(now time.Time, selected string, search, actions, preview bool) {
	var upcoming *motionDrawing
	q.now = now
	q.active = q.active[:0]
	for region := range q.wake {
		q.wake[region] = time.Time{}
	}
	visible := func(region common.ThemeRegion) bool {
		switch region {
		case common.ThemeRegionPreview:
			return preview
		case common.ThemeRegionActionContainer:
			return actions
		case common.ThemeRegionResultItemActive:
			return selected != ""
		default:
			return true
		}
	}
	for i, rule := range q.spec.Rules {
		state := &q.runs[i]
		if state.start.IsZero() {
			continue
		}
		if rule.On == common.MotionSelect && selected == "" || rule.On == common.MotionActionsOpen && !actions || rule.On == common.MotionPreviewOpen && !preview || rule.On == common.MotionSearch && !search {
			*state = rulePlayback{}
			continue
		}
		elapsed := now.Sub(state.start).Milliseconds()
		if rule.Run.Duration >= 0 && elapsed >= rule.Run.Duration {
			if !state.queued {
				*state = rulePlayback{}
				continue
			}
			*state = rulePlayback{start: state.start.Add(time.Duration(rule.Run.Duration) * time.Millisecond), seed: common.MotionSeed(state.seed, 1)}
			elapsed -= rule.Run.Duration
			if elapsed >= rule.Run.Duration {
				*state = rulePlayback{}
				continue
			}
		}
		for region, prior := range q.wake {
			if !visible(region) || !prior.IsZero() && !prior.After(now) {
				continue
			}
			matches := func(name string) bool { d := q.drawings[name]; return d != nil && d.clip.Region == region }
			delay := nextSeededPlay(&rule.Run, elapsed, state.seed, matches)
			if delay < 0 && state.queued {
				if first := nextSeededPlay(&rule.Run, 0, common.MotionSeed(state.seed, 1), matches); first >= 0 {
					delay = rule.Run.Duration - elapsed + first
				}
			}
			if delay < 0 {
				continue
			}
			due := state.start.Add(time.Duration(elapsed+delay) * time.Millisecond)
			// Follow only the selected branch near its deadline. Most
			// fast queries interrupt the delay before any decode starts.
			if q.lookAhead && delay > 0 && upcoming == nil {
				if candidate := q.upcomingClip(&rule.Run, elapsed+delay, state.seed, region); candidate != nil {
					if start := due.Add(-5 * themeFrameInterval); start.After(now) {
						due = start
					} else {
						upcoming = candidate
					}
				}
			}
			if prior.IsZero() || due.Before(prior) {
				q.wake[region] = due
			}
		}
		rule.Run.SampleSeeded(elapsed, state.seed, func(name string, ms int64) {
			d := q.drawings[name]
			if d == nil || !visible(d.clip.Region) {
				return
			}
			if d.head == nil {
				if !q.prepareActive(d) {
					// Playback already requests the next tick. Never wait on decode.
					upcoming = d
					return
				}
				if d.head == nil {
					delete(q.drawings, name)
					return
				}
			}
			q.active = append(q.active, activeDrawing{d, ms})
		})
	}
	if q.lookAhead {
		q.prefetch(upcoming)
	}
}

// Return milliseconds to a matching active or future clip. Check at most
// the current and next iteration, regardless of the authored repeat count.
func nextMotionPlay(s *common.MotionStep, ms int64, matches func(string) bool) int64 {
	return nextSeededPlay(s, ms, 0, matches)
}

// Follow the same branch as SampleSeeded. During an idle suffix wake at
// the next choice boundary, never poll the unselected alternatives.
func nextSeededPlay(s *common.MotionStep, ms int64, seed uint64, matches func(string) bool) int64 {
	if s.Duration >= 0 && ms >= s.Duration {
		return -1
	}
	switch {
	case s.Play != "":
		if matches(s.Play) {
			return 0
		}
	case s.Choose != nil:
		if d := nextSeededPlay(s.Choice(seed), ms, common.MotionSeed(seed, 0), matches); d >= 0 {
			return d
		}
		if s.HasPlay(matches) {
			return s.Duration - ms
		}
		return -1
	case s.Do != nil:
		offset := ms % s.Do.Duration
		if d := nextSeededPlay(s.Do, offset, common.MotionSeed(seed, ms/s.Do.Duration), matches); d >= 0 {
			return d
		}
		remaining := s.Do.Duration - offset
		if offset > 0 && (s.Duration < 0 || ms+remaining < s.Duration) {
			if d := nextSeededPlay(s.Do, 0, common.MotionSeed(seed, ms/s.Do.Duration+1), matches); d >= 0 {
				return remaining + d
			}
		}
	case s.Sequence != nil:
		var start int64
		for i := range s.Sequence {
			step := &s.Sequence[i]
			if d := nextSeededPlay(step, max(int64(0), ms-start), common.MotionSeed(seed, int64(i)), matches); d >= 0 {
				return max(int64(0), start-ms) + d
			}
			if step.Duration < 0 {
				break
			}
			start += step.Duration
		}
	case s.Parallel != nil:
		best := int64(-1)
		for i := range s.Parallel {
			if d := nextSeededPlay(&s.Parallel[i], ms, common.MotionSeed(seed, int64(i)), matches); d >= 0 && (best < 0 || d < best) {
				best = d
			}
		}
		return best
	}
	return -1
}

// Paint target-local views after scheduling. Depth is evaluated per body
// segment, so an occluded head does not hide the rest of a winding path.
func (m *themeMotion) paintSequence(list *ui.DisplayList, r ui.Rect, radius float32, region common.ThemeRegion, layer common.MotionLayer) {
	q := m.sequence
	if m.stopped || q == nil || r.Width <= 0 || r.Height <= 0 {
		return
	}
	clock := &m.main
	if layer == common.MotionOuter {
		q = q.outer
		clock = &m.accessory
	}
	if due := q.wake[region]; !due.IsZero() && clock.invalidate != nil {
		if !due.After(q.now) {
			due = clock.nextTick(q.now)
		}
		clock.request(due, r)
	}
	props := woxview.BuildProps{Theme: m.controls, DisplayScale: list.RasterScale}
	old := list.SetPaintRole("Decoration")
	defer list.SetPaintRole(old)
	for _, active := range q.active {
		d := active.drawing
		if d.clip.Region != region || d.clip.Layer != layer {
			continue
		}
		elapsed := time.Duration(active.elapsed) * time.Millisecond
		list.PushClipRoundedRect(r, radius)
		if p := d.clip.Path; p != nil {
			phase := float64(active.elapsed) / float64(d.clip.DurationMs)
			for i := p.Segments - 1; i >= 0; i-- {
				x, y, a, front := d.curve.pathPose(*p, r, radius, phase, i)
				if !front {
					continue
				}
				drawing := d.head
				if i > 0 && d.body != nil {
					drawing = d.body
				}
				if i > 0 && i == p.Segments-1 && d.tail != nil {
					drawing = d.tail
				}
				size := float32(p.Size)
				transform := ui.TranslationTransform(-size/2, -size/2).Then(ui.RotationTransform(a)).Then(ui.TranslationTransform(x, y))
				list.PushTransform(transform)
				m.painter.Paint(drawing, props, list, ui.Rect{Width: size, Height: size}, elapsed, themeFrameInterval, 1)
				list.PopTransform()
			}
		} else {
			m.painter.Paint(d.head, props, list, r, elapsed, themeFrameInterval, 1)
		}
		list.PopClipRect()
	}
}

// Cache arc lengths in three dimensions. Constant angle increments otherwise
// bunch up the scales and collapse the tail at each end of a long row.
type helixCurve struct {
	width, height, turns float64
	arc                  [257]float64
}

func (c *helixCurve) angle(width, height, turns, phase, offset float64) float64 {
	const steps = 256
	const dt = 2 * math.Pi / steps
	if c.width != width || c.height != height || c.turns != turns {
		c.width, c.height, c.turns = width, height, turns
		for i := 1; i <= steps; i++ {
			dx := width * math.Cos((float64(i)-.5)*dt)
			c.arc[i] = c.arc[i-1] + dt*.5*math.Hypot(dx, height*turns)
		}
	}
	total := c.arc[steps]
	d := math.Mod(phase*total-offset, total)
	if d < 0 {
		d += total
	}
	i := min(steps-1, sort.Search(steps, func(i int) bool { return c.arc[i+1] >= d }))
	return dt * (float64(i) + (d-c.arc[i])/(c.arc[i+1]-c.arc[i]))
}

// pathPose is in logical units. Helix uses a closed forward/return traversal
// around the horizontal axis. Contour samples straight edges and quarter arcs.
func (curve *helixCurve) pathPose(p common.MotionPath, r ui.Rect, radius float32, phase float64, index int) (float32, float32, float32, bool) {
	w, h := float64(r.Width), float64(r.Height)
	inset := min(p.Size*.5, w*.4, h*.4)
	width, height := w-2*inset, h-2*inset
	if p.Kind == common.MotionHelix {
		turns := float64(p.Turns)
		// Sweep the full height so each segment crosses the clip boundary
		// as it passes behind the row. Only Contour uses the vertical inset.
		t := curve.angle(width, h, turns, phase, float64(index)*p.Spacing)
		y, z := math.Sincos(t*turns + math.Pi/4)
		x := w*.5 + width*.5*math.Sin(t)
		angle := math.Atan2(h*turns*z, width*math.Cos(t))
		return r.X + float32(x), r.Y + float32(h*.5*(1+y)), float32(angle), z >= 0
	}
	rad := min(max(float64(radius), 1), width/2, height/2)
	a, b, q := width-2*rad, height-2*rad, math.Pi*rad/2
	perimeter := 2*(a+b) + 4*q
	d := math.Mod(phase*perimeter-float64(index)*p.Spacing, perimeter)
	if d < 0 {
		d += perimeter
	}
	x, y, angle := 0., 0., 0.
	for k := 0; k < 4; k++ {
		line := a
		if k%2 == 1 {
			line = b
		}
		angle = float64(k) * math.Pi / 2
		if d <= line {
			x = [4]float64{rad + d, width, width - rad - d, 0}[k]
			y = [4]float64{0, rad + d, height, height - rad - d}[k]
			break
		}
		d -= line
		if d <= q || k == 3 {
			angle += d / rad
			x = [4]float64{width - rad, width - rad, rad, rad}[k] + rad*math.Sin(angle)
			y = [4]float64{rad, height - rad, height - rad, rad}[k] - rad*math.Cos(angle)
			break
		}
		d -= q
	}
	return r.X + float32(x+inset), r.Y + float32(y+inset), float32(angle), true
}

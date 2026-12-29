package woxview

import (
	"math"
	"sort"
	"time"

	"wox/common/animation"
	ui "wox/ui/runtime"
)

// Resolve offsets before taking tangents. Resizing a non-square canvas can
// change both heading and relative segment lengths, even at the same phase.
type motionCurve struct {
	source    *animation.MotionPath
	segments  []motionSegment
	distances []float64
}

// Position on one cubic is a + t*(b + t*(c + t*d)).
type motionSegment struct{ a, b, c, d ui.Point }

const motionSubdivisions = 16

// Resolve the path once at the scene size. Sample curved intervals at the
// host cadence, preserving exact authored boundaries and discontinuities.
func (t *Timeline) motionFrames(base Style, shape float32, props BuildProps) []ui.LayerKeyframe {
	const maxKeys = 1536
	path := t.resolvePath(props.Width, props.Height)
	frames := make([]ui.LayerKeyframe, 0, min(maxKeys, len(t.Keyframes)+t.Duration*60/1000))
	var heading float64
	for i, k := range t.Keyframes {
		start, steps := 0, 1
		if i > 0 {
			prev := t.Keyframes[i-1]
			start = prev.At
			if k.Curve == animation.Step {
				hold := frames[len(frames)-1]
				hold.At = time.Duration(k.At)*time.Millisecond - time.Nanosecond
				frames = append(frames, hold)
			} else if !holdsFrame(prev, k) {
				steps = ((k.At-start)*60 + 999) / 1000
			}
		}
		if len(frames)+steps > maxKeys {
			return nil
		}
		for j := 1; j <= steps; j++ {
			ms := start + (k.At-start)*j/steps
			var factors timelineFactors
			s, progress, distance := t.channels(base, shape, ms, &factors)
			var delta Style
			path.apply(&delta, distance)
			// Only the tangent wraps at ±180°. Authored spins can span
			// multiple turns and must retain their original direction.
			heading += math.Remainder(float64(delta.Rotate)-heading, 360)
			frames = append(frames, ui.LayerKeyframe{
				At: time.Duration(ms) * time.Millisecond, Progress: progress,
				X: s.TranslateX.Value + delta.TranslateX.Value, Y: s.TranslateY.Value + delta.TranslateY.Value,
				Rotation: (s.Rotate + float32(heading)) * (math.Pi / 180), Scale: unit(s.Scale), Opacity: unit(s.Opacity),
			})
		}
	}
	return frames
}

// Build once per retained layout. Open ends continue the last chord so a
// two-point path is linear and a closed path has a continuous seam.
func (t *Timeline) resolvePath(width, height float32) *motionCurve {
	if t == nil || t.MotionPath == nil {
		return nil
	}
	path := t.MotionPath
	n := len(path.Points)
	count := n - 1
	if path.Closed {
		count++
	}
	at := func(i int) ui.Point {
		p := path.Points[(i+n)%n]
		return ui.Point{X: p.X + max(width, 0)*p.XPercent/100, Y: p.Y + max(height, 0)*p.YPercent/100}
	}
	curve := &motionCurve{source: path, segments: make([]motionSegment, count)}
	fitSpline(curve.segments, n, path.Closed, at)
	if path.Paced {
		// A bounded arc-length table keeps distance lookup independent of DPI.
		curve.distances = make([]float64, count*motionSubdivisions+1)
		last := at(0)
		for i := 1; i < len(curve.distances); i++ {
			current, _ := curve.pose(float32(i) / motionSubdivisions)
			curve.distances[i] = curve.distances[i-1] + math.Hypot(float64(current.X-last.X), float64(current.Y-last.Y))
			last = current
		}
	}
	return curve
}

// Evaluate a fractional segment and its analytic derivative together.
func (curve *motionCurve) pose(position float32) (ui.Point, ui.Point) {
	i := min(int(position), len(curve.segments)-1)
	t := position - float32(i)
	s := curve.segments[i]
	return ui.Point{
		X: s.a.X + t*(s.b.X+t*(s.c.X+t*s.d.X)),
		Y: s.a.Y + t*(s.b.Y+t*(s.c.Y+t*s.d.Y)),
	}, ui.Point{
		X: s.b.X + t*(2*s.c.X+3*t*s.d.X),
		Y: s.b.Y + t*(2*s.c.Y+3*t*s.d.Y),
	}
}

// Path displacement is additive. Authored rotation can correct the natural
// forward direction of the artwork or bank into a turn.
func (curve *motionCurve) apply(s *Style, progress float32) {
	position := progress * float32(len(curve.segments))
	if d := curve.distances; len(d) > 0 && progress > 0 && progress < 1 && d[len(d)-1] > 0 {
		target := float64(progress) * d[len(d)-1]
		i := sort.SearchFloat64s(d, target)
		u := (target - d[i-1]) / (d[i] - d[i-1])
		position = (float32(i-1) + float32(u)) / motionSubdivisions
	}
	point, tangent := curve.pose(position)
	s.TranslateX.Value += point.X
	s.TranslateY.Value += point.Y
	if curve.source.OrientToPath && tangent != (ui.Point{}) {
		s.Rotate += float32(math.Atan2(float64(tangent.Y), float64(tangent.X)) * 180 / math.Pi)
	}
}

// Fit uniform Catmull-Rom segments for both motion and local deformation.
// The point accessor wraps indices on a closed curve.
func fitSpline(segments []motionSegment, n int, closed bool, at func(int) ui.Point) {
	tangent := func(i int) ui.Point {
		l, r := i-1, i+1
		if !closed {
			l = max(0, l)
			r = min(n-1, r)
		}
		before, after := at(l), at(r)
		return ui.Point{X: (after.X - before.X) / float32(r-l), Y: (after.Y - before.Y) / float32(r-l)}
	}
	for i := range segments {
		a, z := at(i), at(i+1)
		b, end := tangent(i), tangent(i+1)
		dx, dy := z.X-a.X, z.Y-a.Y
		segments[i] = motionSegment{a: a, b: b,
			c: ui.Point{X: 3*dx - 2*b.X - end.X, Y: 3*dy - 2*b.Y - end.Y},
			d: ui.Point{X: b.X + end.X - 2*dx, Y: b.Y + end.Y - 2*dy}}
	}
}

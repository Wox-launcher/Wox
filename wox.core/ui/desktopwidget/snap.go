package desktopwidget

import (
	"math"

	ui "wox/ui/runtime"
	"wox/util/screen"
)

// GuideAxis identifies whether a snap guide line runs vertically (X alignment) or horizontally (Y alignment).
type GuideAxis string

const (
	GuideAxisVertical   GuideAxis = "vertical"
	GuideAxisHorizontal GuideAxis = "horizontal"
)

// GuideKind identifies the alignment rule that produced a snap guide.
type GuideKind string

const (
	GuideKindAlign  GuideKind = "align"
	GuideKindGap    GuideKind = "gap"
	GuideKindMargin GuideKind = "margin"
)

const (
	// SnapThreshold is the maximum logical distance from a target edge before snapping activates.
	SnapThreshold = 14
	// SnapGap is the preferred logical spacing maintained between neighboring desktop cards.
	SnapGap = 12
	// SnapScreenMargin is the logical safe inset from each display work area edge.
	SnapScreenMargin = 16
	// SnapNeighborProximity limits gap snapping to cards that are reasonably close on the orthogonal axis.
	SnapNeighborProximity = 80
)

// SnapGuide describes a single alignment guide segment in desktop logical coordinates.
type SnapGuide struct {
	Axis  GuideAxis
	Kind  GuideKind
	Pos   float32
	Start float32
	End   float32
}

// SnapConfig holds density-scaled snapping distances in desktop logical coordinates.
type SnapConfig struct {
	Threshold         float32
	Gap               float32
	ScreenMargin      float32
	NeighborProximity float32
}

// SnapResult reports the adjusted landing frame and the accepted visual guide lines.
type SnapResult struct {
	Rect     ui.Rect
	SnappedX bool
	SnappedY bool
	Guides   []SnapGuide
}

// DefaultSnapConfig returns snapping distances scaled for the given UI density factor.
func DefaultSnapConfig(densityScale float32) SnapConfig {
	if densityScale <= 0 || math.IsNaN(float64(densityScale)) || math.IsInf(float64(densityScale), 0) {
		densityScale = 1
	}
	return SnapConfig{
		Threshold:         SnapThreshold * densityScale,
		Gap:               SnapGap * densityScale,
		ScreenMargin:      SnapScreenMargin * densityScale,
		NeighborProximity: SnapNeighborProximity * densityScale,
	}
}

type snapCandidate struct {
	delta    float32
	distance float32
	kind     GuideKind
	pos      float32
	hasRef   bool
	ref      ui.Rect
}

func betterCandidate(cand, best snapCandidate, hasBest bool) bool {
	if !hasBest {
		return true
	}
	const eps = 0.01
	if cand.distance+eps < best.distance {
		return true
	}
	if best.distance+eps < cand.distance {
		return false
	}
	// Tie-break card alignment and neighbor gaps ahead of outer screen margins.
	candCard := cand.kind != GuideKindMargin
	bestCard := best.kind != GuideKindMargin
	return candCard && !bestCard
}

func intervalGap(aStart, aEnd, bStart, bEnd float32) float32 {
	if aEnd < bStart {
		return bStart - aEnd
	}
	if bEnd < aStart {
		return aStart - bEnd
	}
	return 0
}

func findBestXSnap(moving ui.Rect, others []ui.Rect, workArea screen.Rect, cfg SnapConfig) (snapCandidate, bool) {
	var best snapCandidate
	hasBest := false

	consider := func(target, current float32, kind GuideKind, guidePos float32, ref *ui.Rect) {
		delta := target - current
		dist := float32(math.Abs(float64(delta)))
		if dist > cfg.Threshold {
			return
		}
		cand := snapCandidate{
			delta:    delta,
			distance: dist,
			kind:     kind,
			pos:      guidePos,
		}
		if ref != nil {
			cand.hasRef = true
			cand.ref = *ref
		}
		if betterCandidate(cand, best, hasBest) {
			best = cand
			hasBest = true
		}
	}

	mLeft := moving.X
	mRight := moving.X + moving.Width
	mCenter := moving.X + moving.Width/2

	for i := range others {
		o := others[i]
		oLeft := o.X
		oRight := o.X + o.Width
		oCenter := o.X + o.Width/2

		consider(oLeft, mLeft, GuideKindAlign, oLeft, &o)
		consider(oRight, mRight, GuideKindAlign, oRight, &o)
		consider(oLeft, mRight, GuideKindAlign, oLeft, &o)
		consider(oRight, mLeft, GuideKindAlign, oRight, &o)
		consider(oCenter, mCenter, GuideKindAlign, oCenter, &o)

		if intervalGap(moving.Y, moving.Y+moving.Height, o.Y, o.Y+o.Height) <= cfg.NeighborProximity {
			consider(oRight+cfg.Gap, mLeft, GuideKindGap, oRight+cfg.Gap/2, &o)
			consider(oLeft-cfg.Gap, mRight, GuideKindGap, oLeft-cfg.Gap/2, &o)
		}
	}

	if !workArea.IsEmpty() {
		leftMargin := float32(workArea.X) + cfg.ScreenMargin
		rightMargin := float32(workArea.Right()) - cfg.ScreenMargin
		consider(leftMargin, mLeft, GuideKindMargin, leftMargin, nil)
		consider(rightMargin, mRight, GuideKindMargin, rightMargin, nil)
	}

	return best, hasBest
}

func findBestYSnap(moving ui.Rect, others []ui.Rect, workArea screen.Rect, cfg SnapConfig) (snapCandidate, bool) {
	var best snapCandidate
	hasBest := false

	consider := func(target, current float32, kind GuideKind, guidePos float32, ref *ui.Rect) {
		delta := target - current
		dist := float32(math.Abs(float64(delta)))
		if dist > cfg.Threshold {
			return
		}
		cand := snapCandidate{
			delta:    delta,
			distance: dist,
			kind:     kind,
			pos:      guidePos,
		}
		if ref != nil {
			cand.hasRef = true
			cand.ref = *ref
		}
		if betterCandidate(cand, best, hasBest) {
			best = cand
			hasBest = true
		}
	}

	mTop := moving.Y
	mBottom := moving.Y + moving.Height
	mCenter := moving.Y + moving.Height/2

	for i := range others {
		o := others[i]
		oTop := o.Y
		oBottom := o.Y + o.Height
		oCenter := o.Y + o.Height/2

		consider(oTop, mTop, GuideKindAlign, oTop, &o)
		consider(oBottom, mBottom, GuideKindAlign, oBottom, &o)
		consider(oTop, mBottom, GuideKindAlign, oTop, &o)
		consider(oBottom, mTop, GuideKindAlign, oBottom, &o)
		consider(oCenter, mCenter, GuideKindAlign, oCenter, &o)

		if intervalGap(moving.X, moving.X+moving.Width, o.X, o.X+o.Width) <= cfg.NeighborProximity {
			consider(oBottom+cfg.Gap, mTop, GuideKindGap, oBottom+cfg.Gap/2, &o)
			consider(oTop-cfg.Gap, mBottom, GuideKindGap, oTop-cfg.Gap/2, &o)
		}
	}

	if !workArea.IsEmpty() {
		topMargin := float32(workArea.Y) + cfg.ScreenMargin
		bottomMargin := float32(workArea.Bottom()) - cfg.ScreenMargin
		consider(topMargin, mTop, GuideKindMargin, topMargin, nil)
		consider(bottomMargin, mBottom, GuideKindMargin, bottomMargin, nil)
	}

	return best, hasBest
}

func overlapsAny(r ui.Rect, others []ui.Rect) bool {
	for _, o := range others {
		if rectsOverlap(r, o) {
			return true
		}
	}
	return false
}

func buildGuide(axis GuideAxis, cand snapCandidate, snapped ui.Rect) SnapGuide {
	const pad = float32(16)
	var mStart, mEnd float32
	var rStart, rEnd float32
	if axis == GuideAxisVertical {
		mStart, mEnd = snapped.Y, snapped.Y+snapped.Height
		if cand.hasRef {
			rStart, rEnd = cand.ref.Y, cand.ref.Y+cand.ref.Height
		}
	} else {
		mStart, mEnd = snapped.X, snapped.X+snapped.Width
		if cand.hasRef {
			rStart, rEnd = cand.ref.X, cand.ref.X+cand.ref.Width
		}
	}

	var start, end float32
	switch cand.kind {
	case GuideKindAlign:
		start = min(mStart, rStart)
		end = max(mEnd, rEnd)
	case GuideKindGap:
		ovStart := max(mStart, rStart)
		ovEnd := min(mEnd, rEnd)
		if ovEnd > ovStart {
			start, end = ovStart, ovEnd
		} else {
			mid := (ovStart + ovEnd) / 2
			start, end = mid-pad, mid+pad
		}
	default:
		start = mStart - pad
		end = mEnd + pad
	}

	return SnapGuide{
		Axis:  axis,
		Kind:  cand.kind,
		Pos:   cand.pos,
		Start: start,
		End:   end,
	}
}

// SnapFrame computes Figma/Keynote-style alignment, uniform gap, and screen margin snapping
// for a dragged desktop card frame in logical coordinates.
// If moving did not originally overlap any other card, snap axes that would introduce a new
// overlap are rolled back (trying combined, X-only, Y-only, then original frame).
func SnapFrame(moving ui.Rect, others []ui.Rect, workArea screen.Rect, cfg SnapConfig) SnapResult {
	xCand, hasX := findBestXSnap(moving, others, workArea, cfg)
	yCand, hasY := findBestYSnap(moving, others, workArea, cfg)

	apply := func(useX, useY bool) ui.Rect {
		r := moving
		if useX {
			r.X += xCand.delta
		}
		if useY {
			r.Y += yCand.delta
		}
		if !workArea.IsEmpty() {
			r = clampRect(float64(r.X), float64(r.Y), float64(r.Width), float64(r.Height), workArea)
		}
		return r
	}

	originallyOverlapping := overlapsAny(moving, others)
	useX, useY := hasX, hasY
	finalRect := apply(useX, useY)

	if !originallyOverlapping && (useX || useY) && overlapsAny(finalRect, others) {
		switch {
		case hasX && hasY && !overlapsAny(apply(true, false), others):
			useX, useY = true, false
			finalRect = apply(true, false)
		case hasX && hasY && !overlapsAny(apply(false, true), others):
			useX, useY = false, true
			finalRect = apply(false, true)
		default:
			useX, useY = false, false
			finalRect = apply(false, false)
		}
	}

	var guides []SnapGuide
	if useX {
		guides = append(guides, buildGuide(GuideAxisVertical, xCand, finalRect))
	}
	if useY {
		guides = append(guides, buildGuide(GuideAxisHorizontal, yCand, finalRect))
	}

	return SnapResult{
		Rect:     finalRect,
		SnappedX: useX,
		SnappedY: useY,
		Guides:   guides,
	}
}

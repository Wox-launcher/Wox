package edition2026

import (
	"math"
	"sort"
	woxui "wox/ui/runtime"
	"wox/wrapped"
)

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	inv := 1 - t
	return 1 - inv*inv*inv
}

// paintBauhausSunrise draws the crisp geometric sunrise for the Workday card.
func paintBauhausSunrise(list *woxui.DisplayList, bounds woxui.Rect, progress float32) {
	sx := bounds.Width / 72
	sy := bounds.Height / 64
	rise := easeOutCubic(clamp01((progress - 0.15) / 0.55))
	yShift := (1 - rise) * 8 * sy

	horizonY := bounds.Y + 50*sy
	list.PushClipRect(woxui.Rect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: 50 * sy})
	// Sun disc clipped above horizon
	sunR := 13 * min(sx, sy)
	sunX := bounds.X + 36*sx - sunR
	sunY := horizonY - sunR + yShift
	list.FillRoundedRect(woxui.Rect{X: sunX, Y: sunY, Width: sunR * 2, Height: sunR * 2}, sunR, colorWithAlpha(colorAmber, uint8(240*rise)))

	// Radial sunbeam ticks
	if rise > 0.3 {
		beamAlpha := uint8(230 * clamp01((rise-0.3)/0.7))
		beamColor := colorWithAlpha(colorTextPrimary, beamAlpha)
		list.FillRoundedRect(woxui.Rect{X: bounds.X + 35*sx, Y: bounds.Y + 23*sy + yShift, Width: 2 * sx, Height: 6 * sy}, 1, beamColor)
		list.FillRoundedRect(woxui.Rect{X: bounds.X + 18*sx, Y: bounds.Y + 31*sy + yShift, Width: 4 * sx, Height: 2 * sy}, 1, beamColor)
		list.FillRoundedRect(woxui.Rect{X: bounds.X + 50*sx, Y: bounds.Y + 31*sy + yShift, Width: 4 * sx, Height: 2 * sy}, 1, beamColor)
	}
	list.PopClipRect()

	// Horizon line
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 8*sx, Y: horizonY, Width: 56 * sx, Height: 1.8 * sy}, 1, colorWithAlpha(colorTextPrimary, 55))
}

// paintBauhausBedMoon draws the minimalist bed + crescent moon for the Weekend card.
func paintBauhausBedMoon(list *woxui.DisplayList, bounds woxui.Rect, progress float32) {
	sx := bounds.Width / 72
	sy := bounds.Height / 64
	moonAlpha := uint8(255 * easeOutCubic(clamp01((progress-0.25)/0.5)))

	// Crescent moon (outer amber circle + inner canvas cutout)
	moonR := 6.5 * min(sx, sy)
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 46*sx, Y: bounds.Y + 10*sy, Width: moonR * 2, Height: moonR * 2}, moonR, colorWithAlpha(colorAmber, moonAlpha))
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 49.5*sx, Y: bounds.Y + 9*sy, Width: moonR * 1.7, Height: moonR * 1.7}, moonR, colorCanvas)

	// Floor line
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 6*sx, Y: bounds.Y + 56*sy, Width: 60 * sx, Height: 1.6 * sy}, 1, colorWithAlpha(colorTextPrimary, 45))
	// Headboard & legs & bed frame
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 13*sx, Y: bounds.Y + 30*sy, Width: 2.4 * sx, Height: 26 * sy}, 1, colorTextPrimary)
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 56*sx, Y: bounds.Y + 48*sy, Width: 2.4 * sx, Height: 8 * sy}, 1, colorTextPrimary)
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 13*sx, Y: bounds.Y + 48*sy, Width: 45 * sx, Height: 2.4 * sy}, 1, colorTextPrimary)
	// Warm amber pillow
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 17*sx, Y: bounds.Y + 39*sy, Width: 11 * sx, Height: 7 * sy}, 3*min(sx, sy), colorAmber)
	// Cozy blanket
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 30*sx, Y: bounds.Y + 39*sy, Width: 28 * sx, Height: 9 * sy}, 3*min(sx, sy), colorWithAlpha(colorTextPrimary, 230))
}

// paintBauhausDeskLamp draws the architectural desk lamp with an animated amber light cone.
func paintBauhausDeskLamp(list *woxui.DisplayList, bounds woxui.Rect, progress float32) {
	sx := bounds.Width / 72
	sy := bounds.Height / 64
	beamT := easeOutCubic(clamp01((progress - 0.35) / 0.45))

	if beamT > 0.01 {
		cone := []woxui.Point{
			{X: bounds.X + 15*sx, Y: bounds.Y + 24*sy},
			{X: bounds.X + 33*sx, Y: bounds.Y + 24*sy},
			{X: bounds.X + 44*sx, Y: bounds.Y + 57*sy},
			{X: bounds.X + 4*sx, Y: bounds.Y + 57*sy},
		}
		list.FillConvexPolygon(cone, colorWithAlpha(colorAmber, uint8(44*beamT)))
		bulbR := 3 * min(sx, sy)
		list.FillRoundedRect(woxui.Rect{X: bounds.X + 24*sx - bulbR, Y: bounds.Y + 24*sy - bulbR, Width: bulbR * 2, Height: bulbR * 2}, bulbR, colorWithAlpha(colorAmber, uint8(255*beamT)))
	}

	// Desk line
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 6*sx, Y: bounds.Y + 57*sy, Width: 58 * sx, Height: 1.6 * sy}, 1, colorWithAlpha(colorTextPrimary, 45))
	// Base
	list.FillRoundedRect(woxui.Rect{X: bounds.X + 40*sx, Y: bounds.Y + 52*sy, Width: 18 * sx, Height: 5 * sy}, 2.5*min(sx, sy), colorTextPrimary)
	// Vertical & angled arm segments via convex polygons
	arm1 := []woxui.Point{
		{X: bounds.X + 48*sx, Y: bounds.Y + 52*sy},
		{X: bounds.X + 50*sx, Y: bounds.Y + 52*sy},
		{X: bounds.X + 54*sx, Y: bounds.Y + 26*sy},
		{X: bounds.X + 52*sx, Y: bounds.Y + 26*sy},
	}
	list.FillConvexPolygon(arm1, colorTextPrimary)
	arm2 := []woxui.Point{
		{X: bounds.X + 52*sx, Y: bounds.Y + 27*sy},
		{X: bounds.X + 54*sx, Y: bounds.Y + 25*sy},
		{X: bounds.X + 31*sx, Y: bounds.Y + 14*sy},
		{X: bounds.X + 30*sx, Y: bounds.Y + 16*sy},
	}
	list.FillConvexPolygon(arm2, colorTextPrimary)
	// Shade
	shade := []woxui.Point{
		{X: bounds.X + 20*sx, Y: bounds.Y + 12*sy},
		{X: bounds.X + 31*sx, Y: bounds.Y + 12*sy},
		{X: bounds.X + 36*sx, Y: bounds.Y + 24*sy},
		{X: bounds.X + 12*sx, Y: bounds.Y + 24*sy},
	}
	list.FillConvexPolygon(shade, colorTextPrimary)
}

// paintHeatmap draws the 52x7 dot-matrix calendar with an intentional pause across QuietGap.
func heatmapMetrics(bounds woxui.Rect, daysCount int) (cols int, dotSize, gap, offsetX, offsetY float32) {
	cols = (daysCount + 6) / 7
	if cols < 52 {
		cols = 52
	}
	const pad float32 = 4
	gap = 4
	innerW := max(1, bounds.Width-2*pad)
	innerH := max(1, bounds.Height-2*pad)
	cellW := (innerW - gap*float32(cols-1)) / float32(cols)
	cellH := (innerH - gap*6) / 7
	dotSize = min(cellW, cellH)
	if dotSize < 3 {
		dotSize = 3
	}
	offsetX = (bounds.Width - (float32(cols)*dotSize + float32(cols-1)*gap)) / 2
	offsetY = (bounds.Height - (7*dotSize + 6*gap)) / 2
	return cols, dotSize, gap, offsetX, offsetY
}

func paintHeatmap(
	list *woxui.DisplayList,
	bounds woxui.Rect,
	days []wrapped.DayBucket,
	busiestDate string,
	milestoneDate string,
	quietGap wrapped.QuietGapReport,
	progress float32,
	hoveredIdx int,
) {
	if len(days) == 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	cols, dotSize, gap, offsetX, offsetY := heatmapMetrics(bounds, len(days))

	var maxCount int64 = 1
	for _, d := range days {
		if d.Count > maxCount {
			maxCount = d.Count
		}
	}

	// Pause sweep by ~15% of timeline duration when passing quietGap.
	sweepCol := int(progress * float32(cols))
	if quietGap.Valid && quietGap.StartCol > 0 && quietGap.StartCol < cols-2 {
		pauseStart := float32(quietGap.StartCol) / float32(cols) * 0.84
		pauseEnd := pauseStart + 0.16
		if progress < pauseStart {
			sweepCol = int((progress / pauseStart) * float32(quietGap.StartCol))
		} else if progress < pauseEnd {
			sweepCol = quietGap.StartCol
		} else {
			rem := (progress - pauseEnd) / (1 - pauseEnd)
			sweepCol = quietGap.StartCol + int(rem*float32(cols-quietGap.StartCol))
		}
	}
	if progress >= 0.99 {
		sweepCol = cols
	}

	for i, d := range days {
		col := i / 7
		row := i % 7
		if col > sweepCol {
			continue
		}
		x := bounds.X + offsetX + float32(col)*(dotSize+gap)
		y := bounds.Y + offsetY + float32(row)*(dotSize+gap)
		rect := woxui.Rect{X: x, Y: y, Width: dotSize, Height: dotSize}
		radius := dotSize / 2

		isBusiest := busiestDate != "" && d.Date == busiestDate
		isMilestone := milestoneDate != "" && d.Date == milestoneDate

		var colColor woxui.Color
		if isBusiest {
			colColor = colorAmber
		} else if isMilestone {
			colColor = colorTextPrimary
		} else if d.Count == 0 {
			colColor = colorWithAlpha(colorTextPrimary, 18)
		} else {
			ratio := float32(d.Count) / float32(maxCount)
			switch {
			case ratio < 0.25:
				colColor = colorWithAlpha(colorAmber, 68)
			case ratio < 0.55:
				colColor = colorWithAlpha(colorAmber, 138)
			default:
				colColor = colorWithAlpha(colorAmber, 214)
			}
		}

		list.FillRoundedRect(rect, radius, colColor)
		if (isBusiest || isMilestone || i == hoveredIdx) && progress > 0.82 {
			ringRect := woxui.Rect{X: x - 2, Y: y - 2, Width: dotSize + 4, Height: dotSize + 4}
			ringColor := colorAmber
			if isMilestone {
				ringColor = colorTextPrimary
			}
			list.StrokeRoundedRect(ringRect, (dotSize+4)/2, 1.5, ringColor)
		}
	}
}

// hitTestHeatmap returns the index in days under localPoint, or -1.
func hitTestHeatmap(bounds woxui.Rect, daysCount int, localPoint woxui.Point) int {
	if daysCount == 0 || bounds.Width <= 0 || bounds.Height <= 0 {
		return -1
	}
	cols, dotSize, gap, offsetX, offsetY := heatmapMetrics(bounds, daysCount)

	relX := localPoint.X - offsetX
	relY := localPoint.Y - offsetY
	if relX < 0 || relY < 0 {
		return -1
	}
	col := int(relX / (dotSize + gap))
	row := int(relY / (dotSize + gap))
	if col < 0 || col >= cols || row < 0 || row >= 7 {
		return -1
	}
	idx := col*7 + row
	if idx < 0 || idx >= daysCount {
		return -1
	}
	return idx
}

// paintHourlyBars draws the 24-hour vertical bar chart with staggered rise.
func paintHourlyBars(list *woxui.DisplayList, bounds woxui.Rect, hours [24]wrapped.HourBucket, peakHour int, progress float32, hoveredHour int) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	var maxVal int64 = 1
	for _, h := range hours {
		if h.Count > maxVal {
			maxVal = h.Count
		}
	}

	gap := float32(4)
	barW := (bounds.Width - gap*23) / 24
	if barW < 4 {
		barW = 4
	}
	baseY := bounds.Y + bounds.Height - 2
	list.FillRect(woxui.Rect{X: bounds.X, Y: baseY, Width: bounds.Width, Height: 1}, colorHairline)

	for i := 0; i < 24; i++ {
		localT := easeOutCubic(clamp01((progress - float32(i)*0.015) / 0.45))
		ratio := float32(hours[i].Count) / float32(maxVal)
		barH := max(float32(3), ratio*(bounds.Height-8)) * localT
		x := bounds.X + float32(i)*(barW+gap)
		y := baseY - barH

		col := colorWithAlpha(colorTextPrimary, 50)
		if i >= 21 || i <= 2 {
			col = colorWithAlpha(colorTextPrimary, 145)
		}
		if i == peakHour {
			col = colorAmber
		}
		if i == hoveredHour {
			col = colorTextPrimary
			if i == peakHour {
				col = colorAmber
			}
		}
		list.FillRoundedRect(woxui.Rect{X: x, Y: y, Width: barW, Height: barH}, 2, col)
	}
}

// paintCrossoverChart draws the dual-trajectory app takeover animation (e.g., Cursor overtaking VS Code).
func paintCrossoverChart(
	list *woxui.DisplayList,
	bounds woxui.Rect,
	story wrapped.AppStory,
	primaryImg *woxui.Image,
	secondaryImg *woxui.Image,
	progress float32,
) {
	if bounds.Width <= 24 || bounds.Height <= 24 {
		return
	}
	padX := float32(14)
	padY := float32(14)
	plotW := bounds.Width - padX*2
	plotH := bounds.Height - padY*2

	var maxV int64 = 1
	firstPrimaryMonth := -1
	for m := 0; m < 12; m++ {
		if story.PrimaryCurve[m] > maxV {
			maxV = story.PrimaryCurve[m]
		}
		if story.SecondaryCurve[m] > maxV {
			maxV = story.SecondaryCurve[m]
		}
		if story.PrimaryCurve[m] > 0 && firstPrimaryMonth < 0 {
			firstPrimaryMonth = m
		}
	}
	if firstPrimaryMonth < 0 {
		firstPrimaryMonth = 0
	}

	// Horizontal guide hairlines
	for _, frac := range []float32{0.2, 0.55, 0.9} {
		y := bounds.Y + padY + plotH*frac
		list.FillRect(woxui.Rect{X: bounds.X + padX, Y: y, Width: plotW, Height: 1}, colorWithAlpha(colorTextPrimary, 16))
	}

	pointFor := func(month int, val int64) woxui.Point {
		x := bounds.X + padX + (float32(month)/11)*plotW
		y := bounds.Y + padY + plotH*(1-float32(val)/float32(maxV))
		return woxui.Point{X: x, Y: y}
	}

	drawT := easeOutCubic(clamp01((progress - 0.1) / 0.78))
	drawPolyline := func(curve [12]int64, startM int, col woxui.Color, width float32) woxui.Point {
		span := 11 - startM
		if span <= 0 {
			return pointFor(startM, curve[startM])
		}
		curFloat := float32(startM) + drawT*float32(span)
		var lastPt woxui.Point
		for m := startM; m < 11; m++ {
			if float32(m) >= curFloat {
				break
			}
			p1 := pointFor(m, curve[m])
			p2 := pointFor(m+1, curve[m+1])
			segT := clamp01(curFloat - float32(m))
			endPt := woxui.Point{
				X: p1.X + (p2.X-p1.X)*segT,
				Y: p1.Y + (p2.Y-p1.Y)*segT,
			}
			drawThickSegment(list, p1, endPt, width, col)
			lastPt = endPt
		}
		return lastPt
	}

	// Secondary (older leader) curve
	secPos := drawPolyline(story.SecondaryCurve, 0, colorWithAlpha(colorTextPrimary, 120), 2)
	// Primary (rising challenger) curve
	priPos := drawPolyline(story.PrimaryCurve, firstPrimaryMonth, colorAmber, 2.5)

	// Crossing vertical callout at OvertakeMonth
	if story.OvertakeMonth >= 1 && story.OvertakeMonth <= 12 && drawT >= float32(story.OvertakeMonth-1)/11 {
		ovM := story.OvertakeMonth - 1
		ovPt := pointFor(ovM, story.PrimaryCurve[ovM])
		list.FillRect(woxui.Rect{X: ovPt.X, Y: bounds.Y + padY, Width: 1, Height: plotH}, colorWithAlpha(colorAmber, 90))
		list.FillRoundedRect(woxui.Rect{X: ovPt.X - 4, Y: ovPt.Y - 4, Width: 8, Height: 8}, 4, colorAmber)
	}

	// Draw travelling app icons along the curve tips
	drawBadge := func(pt woxui.Point, img *woxui.Image, fallback woxui.Color) {
		r := woxui.Rect{X: pt.X - 10, Y: pt.Y - 10, Width: 20, Height: 20}
		list.FillRoundedRect(woxui.Rect{X: r.X - 2, Y: r.Y - 2, Width: 24, Height: 24}, 6, colorCanvas)
		if img != nil {
			list.DrawImage(img, r)
		} else {
			list.FillRoundedRect(r, 5, fallback)
		}
	}

	if drawT > 0.02 {
		drawBadge(secPos, secondaryImg, colorWithAlpha(colorTextPrimary, 180))
		drawBadge(priPos, primaryImg, colorAmber)
	}
}

func drawThickSegment(list *woxui.DisplayList, a, b woxui.Point, thickness float32, color woxui.Color) {
	dx := b.X - a.X
	dy := b.Y - a.Y
	dist := float32(math.Hypot(float64(dx), float64(dy)))
	if dist < 0.5 {
		return
	}
	nx := -dy / dist * (thickness / 2)
	ny := dx / dist * (thickness / 2)
	poly := []woxui.Point{
		{X: a.X + nx, Y: a.Y + ny},
		{X: b.X + nx, Y: b.Y + ny},
		{X: b.X - nx, Y: b.Y - ny},
		{X: a.X - nx, Y: a.Y - ny},
	}
	list.FillConvexPolygon(poly, color)
}

// paintFingerprint draws the 52-week vertical bar waveform.
func paintFingerprint(list *woxui.DisplayList, bounds woxui.Rect, weeks [52]int64, progress float32, hoveredWeek int) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	var maxW int64 = 1
	var peakW int
	for i, w := range weeks {
		if w > maxW {
			maxW = w
			peakW = i
		}
	}
	gap := float32(3)
	barW := (bounds.Width - gap*51) / 52
	if barW < 2 {
		barW = 2
	}
	baseY := bounds.Y + bounds.Height

	for i := 0; i < 52; i++ {
		t := easeOutCubic(clamp01((progress - float32(i)*0.008) / 0.35))
		ratio := float32(weeks[i]) / float32(maxW)
		barH := max(float32(3), ratio*bounds.Height) * t
		x := bounds.X + float32(i)*(barW+gap)
		y := baseY - barH

		col := colorWithAlpha(colorTextPrimary, 130)
		if weeks[i] == 0 {
			col = colorWithAlpha(colorTextPrimary, 24)
		} else if i == peakW {
			col = colorAmber
		}
		if i == hoveredWeek {
			col = colorAmber
		}
		list.FillRoundedRect(woxui.Rect{X: x, Y: y, Width: barW, Height: barH}, 1.5, col)
	}
}

func smoothstep(edge0, edge1, x float32) float32 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

// paintPostcardIconWall draws a subtle, gradient-faded mosaic of the user's app and plugin icons behind the Postcard.
func paintPostcardIconWall(
	list *woxui.DisplayList,
	bounds woxui.Rect,
	wallIcons []*woxui.Image,
	privacyMode bool,
	progress float32,
) {
	if bounds.Width <= 0 || bounds.Height <= 0 || progress <= 0 {
		return
	}
	// Restrict the mosaic strictly to the lower-right negative-space region so it never overlaps
	// the header, 52-week fingerprint chart, left-side text, or bottom note band.
	zoneTop := bounds.Y + 242
	zoneBottom := bounds.Y + bounds.Height - 58
	zoneLeft := bounds.X + bounds.Width*0.42
	zoneRight := bounds.X + bounds.Width - 28
	if zoneRight <= zoneLeft || zoneBottom <= zoneTop {
		return
	}
	zone := woxui.Rect{
		X:      zoneLeft,
		Y:      zoneTop,
		Width:  zoneRight - zoneLeft,
		Height: zoneBottom - zoneTop,
	}
	list.PushClipRect(zone)
	defer list.PopClipRect()

	const tileSize float32 = 36
	const gap float32 = 12
	const step = tileSize + gap
	reveal := easeOutCubic(clamp01(progress))

	focusX := zone.X + zone.Width*0.62
	focusY := zone.Y + zone.Height*0.52

	type wallTile struct {
		x, y   float32
		cx, cy float32
		r, c   int
		alpha  float32
		distSq float32
	}

	cols := int(zone.Width/step) + 2
	rows := int(zone.Height/step) + 2
	tiles := make([]wallTile, 0, rows*(cols+1))
	for r := 0; r < rows; r++ {
		staggerX := float32(0)
		if r%2 == 1 {
			staggerX = step * 0.5
		}
		y := zone.Y + float32(r)*step + 4
		if y > zone.Y+zone.Height {
			break
		}
		for c := -1; c < cols; c++ {
			x := zone.X + float32(c)*step + staggerX
			if x+tileSize < zone.X || x > zone.X+zone.Width {
				continue
			}
			cx := x + tileSize*0.5
			cy := y + tileSize*0.5
			nx := (cx - zone.X) / zone.Width
			ny := (cy - zone.Y) / zone.Height

			// Feather softly along the left, top, and bottom edges of the safe region,
			// with a subtle focal lift at the center where high-frequency apps sit.
			gx := smoothstep(0.0, 0.42, nx)
			gy := smoothstep(0.0, 0.25, ny) * (1 - 0.30*smoothstep(0.82, 1.0, ny))
			dx := cx - focusX
			dy := cy - focusY
			distSq := dx*dx + dy*dy
			radial := 1 - 0.35*smoothstep(0, (zone.Width*0.55)*(zone.Width*0.55), distSq)
			alpha := float32(0.42) * gx * gy * radial * reveal
			if alpha < 0.015 {
				continue
			}
			tiles = append(tiles, wallTile{x: x, y: y, cx: cx, cy: cy, r: r, c: c, alpha: alpha, distSq: distSq})
		}
	}

	// Sort outward from the focal center so the highest-frequency apps land at the center.
	sort.Slice(tiles, func(i, j int) bool {
		return tiles[i].distSq < tiles[j].distSq
	})

	for i, t := range tiles {
		tileRect := woxui.Rect{X: t.x, Y: t.y, Width: tileSize, Height: tileSize}
		list.FillRoundedRect(tileRect, 9, colorWithAlpha(colorSurface, uint8(200*t.alpha)))
		list.StrokeRoundedRect(tileRect, 9, 1, colorWithAlpha(colorTextPrimary, uint8(45*t.alpha)))

		innerRect := woxui.Rect{X: t.x + 6, Y: t.y + 6, Width: tileSize - 12, Height: tileSize - 12}
		if !privacyMode && len(wallIcons) > 0 {
			img := wallIcons[i%len(wallIcons)]
			if img != nil {
				list.BeginOpacity(innerRect, t.alpha)
				list.DrawImage(img, innerRect)
				list.EndOpacity(innerRect, t.alpha)
				continue
			}
		}
		if (t.r+t.c)%5 == 0 {
			dotRect := woxui.Rect{X: t.cx - 3.5, Y: t.cy - 3.5, Width: 7, Height: 7}
			list.FillRoundedRect(dotRect, 3.5, colorWithAlpha(colorAmber, uint8(190*t.alpha)))
		} else {
			markRect := woxui.Rect{X: t.cx - 5, Y: t.cy - 5, Width: 10, Height: 10}
			list.FillRoundedRect(markRect, 3, colorWithAlpha(colorTextPrimary, uint8(90*t.alpha)))
		}
	}
}

func paintDashedUnderline(list *woxui.DisplayList, bounds woxui.Rect, color woxui.Color) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	const dashW float32 = 5
	const gapW float32 = 4
	y := bounds.Y + max(0, bounds.Height-1.2)
	for x := bounds.X; x < bounds.X+bounds.Width; x += dashW + gapW {
		w := min(dashW, bounds.X+bounds.Width-x)
		if w <= 0 {
			break
		}
		list.FillRoundedRect(woxui.Rect{X: x, Y: y, Width: w, Height: 1.2}, 0.6, color)
	}
}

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

// Painting and hover testing share the same logical calendar grid.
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

// A wave assembles the calendar, then the busiest day sends a pulse through nearby dots.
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
	peak := -1
	for i, d := range days {
		maxCount = max(maxCount, d.Count)
		if busiestDate != "" && d.Date == busiestDate {
			peak = i
		}
	}

	for i, d := range days {
		col, row := i/7, i%7
		x := bounds.X + offsetX + float32(col)*(dotSize+gap)
		y := bounds.Y + offsetY + float32(row)*(dotSize+gap)
		rect := woxui.Rect{X: x, Y: y, Width: dotSize, Height: dotSize}
		radius := dotSize / 2

		isBusiest := i == peak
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

		if progress < 1 && i != hoveredIdx {
			// Keep the wave moving through empty months. The center row leads the edges.
			sweep := float32(col) / float32(cols-1)
			if quietGap.Valid && quietGap.StartCol > 0 && quietGap.StartCol < cols-2 {
				sweep *= .9
				if col >= quietGap.StartCol {
					sweep += .1
				}
			}
			age := progress - .52*sweep - .008*float32((row-3)*(row-3))
			if age <= 0 {
				continue
			}
			grow := easeOutCubic(age / .09)
			crest := smoothstep(0, .055, age) * (1 - smoothstep(.055, .17, age))
			scale := grow + .17*crest
			// The transient light is neutral on inactive dates to distinguish it from usage.
			flash := colorWithAlpha(colorTextPrimary, 108)
			if d.Count > 0 {
				flash = lerpColor(colorAmber, colorTextPrimary, .62)
			}
			colColor = lerpColor(colColor, flash, crest)
			if peak >= 0 && progress > .68 && col >= peak/7-7 && col <= peak/7+7 {
				distance := float32(math.Hypot(float64(col-peak/7), float64(row-peak%7)))
				rippleAge := progress - .68 - .025*distance
				ripple := smoothstep(0, .045, rippleAge) * (1 - smoothstep(.045, .15, rippleAge)) * (1 - clamp01(distance/7))
				scale += .20 * ripple
				if d.Count > 0 {
					colColor = lerpColor(colColor, lerpColor(colorAmber, colorTextPrimary, .78), ripple)
				} else {
					colColor = lerpColor(colColor, colorWithAlpha(colorTextPrimary, 92), ripple)
				}
			}
			radius *= scale
			rect.Width, rect.Height = 2*radius, 2*radius
			rect.X += dotSize/2 - radius
			rect.Y += dotSize/2 - radius + (1-grow)*float32(3-row)*(dotSize+gap)*.75
		}
		list.FillRoundedRect(rect, radius, colColor)
		if isBusiest && progress > .68 && progress < .98 {
			// Draw the expanding outline inside the calendar even for dates at its edges.
			t := (progress - .68) / .30
			r := dotSize/2 + (dotSize+gap)*4*easeOutCubic(t)
			list.PushClipRect(bounds)
			list.StrokeRoundedRect(woxui.Rect{X: x + dotSize/2 - r, Y: y + dotSize/2 - r, Width: r * 2, Height: r * 2}, r, 1.5, colorWithAlpha(colorAmber, uint8(195*(1-t)*(1-t))))
			list.PopClipRect()
		}
		if i == hoveredIdx || ((isBusiest || isMilestone) && progress > .74) {
			ringRect := woxui.Rect{X: x - 2, Y: y - 2, Width: dotSize + 4, Height: dotSize + 4}
			ringColor := colorAmber
			if isMilestone {
				ringColor = colorTextPrimary
			}
			if i != hoveredIdx && progress < 1 {
				ringColor = colorWithAlpha(ringColor, uint8(255*smoothstep(.74, .84, progress)))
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

// paintPostcardIconWall draws a subtle, gradient-faded mosaic of the user's app and plugin icons beside the sign-off.
func paintPostcardIconWall(
	list *woxui.DisplayList,
	zone woxui.Rect,
	wallIcons []*woxui.Image,
	privacyMode bool,
	progress float32,
) {
	if zone.Width <= 0 || zone.Height <= 0 || progress <= 0 {
		return
	}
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
		if y+tileSize > zone.Y+zone.Height {
			break
		}
		for c := 0; c < cols; c++ {
			x := zone.X + float32(c)*step + staggerX
			if x+tileSize > zone.X+zone.Width {
				break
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

// paintInseparablePair draws two framed app tiles connected by an animated amber bridge with pulse dots.
func paintInseparablePair(
	list *woxui.DisplayList,
	bounds woxui.Rect,
	primaryImg *woxui.Image,
	secondaryImg *woxui.Image,
	primaryChar string,
	secondaryChar string,
	privacyMode bool,
	progress float32,
) {
	if bounds.Width < 120 || bounds.Height < 48 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	tileSize := min(float32(48), bounds.Height-8)
	cy := bounds.Y + bounds.Height*0.5
	leftX := bounds.X + 8
	rightX := bounds.X + bounds.Width - tileSize - 8

	drawTile := func(x float32, img *woxui.Image, accent bool) {
		rect := woxui.Rect{X: x, Y: cy - tileSize/2, Width: tileSize, Height: tileSize}
		border := colorHairline
		if accent {
			border = colorWithAlpha(colorAmber, uint8(160*p+60*(1-p)))
		}
		list.FillRoundedRect(rect, 11, colorSurface)
		list.StrokeRoundedRect(rect, 11, 1.2, border)
		if !privacyMode && img != nil {
			pad := float32(9)
			inner := woxui.Rect{X: rect.X + pad, Y: rect.Y + pad, Width: rect.Width - pad*2, Height: rect.Height - pad*2}
			list.DrawImage(img, inner)
		} else {
			dotR := float32(5)
			dotCol := colorWithAlpha(colorTextPrimary, 140)
			if accent && !privacyMode {
				dotCol = colorAmber
			}
			list.FillRoundedRect(woxui.Rect{X: rect.X + tileSize/2 - dotR, Y: cy - dotR, Width: dotR * 2, Height: dotR * 2}, dotR, dotCol)
		}
	}

	// Connecting bridge line lighting up left to right.
	bridgeStart := leftX + tileSize + 8
	bridgeEnd := rightX - 8
	bridgeW := max(0, bridgeEnd-bridgeStart)
	if bridgeW > 0 {
		list.FillRoundedRect(woxui.Rect{X: bridgeStart, Y: cy - 1, Width: bridgeW, Height: 2}, 1, colorWithAlpha(colorTextPrimary, 32))
		litW := bridgeW * p
		if litW > 1 {
			list.FillRoundedRect(woxui.Rect{X: bridgeStart, Y: cy - 1.2, Width: litW, Height: 2.4}, 1.2, colorAmber)
		}
		// Subtle relay dots along the lit bridge.
		for i := 0; i < 3; i++ {
			frac := float32(i+1) / 4
			if p >= frac*0.92 {
				dx := bridgeStart + bridgeW*frac
				list.FillRoundedRect(woxui.Rect{X: dx - 2.5, Y: cy - 2.5, Width: 5, Height: 5}, 2.5, colorAmber)
			}
		}
		// Travelling pulse bead.
		if p > 0.04 && p < 0.99 {
			bx := bridgeStart + litW
			list.FillRoundedRect(woxui.Rect{X: bx - 4.5, Y: cy - 4.5, Width: 9, Height: 9}, 4.5, colorWithAlpha(colorAmber, 220))
		}
	}

	drawTile(leftX, primaryImg, true)
	drawTile(rightX, secondaryImg, false)
	_ = primaryChar
	_ = secondaryChar
}

// paintWeekendSplitBar renders a 7-day cadence indicator emphasizing Saturday/Sunday launches.
func paintWeekendSplitBar(list *woxui.DisplayList, bounds woxui.Rect, totalCount, weekendCount int64, progress float32) {
	if bounds.Width <= 20 || bounds.Height <= 16 || totalCount <= 0 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	ratio := float32(weekendCount) / float32(totalCount)
	if ratio > 1 {
		ratio = 1
	}
	barH := float32(8)
	y := bounds.Y + bounds.Height*0.35
	list.FillRoundedRect(woxui.Rect{X: bounds.X, Y: y, Width: bounds.Width, Height: barH}, 4, colorTrackBg)
	wkW := bounds.Width * ratio * p
	if wkW > 4 {
		list.FillRoundedRect(woxui.Rect{X: bounds.X, Y: y, Width: wkW, Height: barH}, 4, colorAmber)
	}
	// 7-day cadence dots (Mon..Fri muted, Sat..Sun amber)
	dotY := y + barH + 16
	step := min(float32(28), bounds.Width/7)
	for i := 0; i < 7; i++ {
		cx := bounds.X + float32(i)*step + 6
		isWeekend := i >= 5
		col := colorWithAlpha(colorTextPrimary, uint8(50*p))
		r := float32(4)
		if isWeekend {
			col = colorWithAlpha(colorAmber, uint8(230*p))
			r = 5
		}
		list.FillRoundedRect(woxui.Rect{X: cx - r, Y: dotY - r, Width: r * 2, Height: r * 2}, r, col)
	}
}

// paintMonthlySparkBars contrasts a spike month against the following quiet month.
func paintMonthlySparkBars(list *woxui.DisplayList, bounds woxui.Rect, spikeCount, afterCount int64, progress float32) {
	if bounds.Width <= 20 || bounds.Height <= 20 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	maxVal := max(int64(1), max(spikeCount, afterCount))
	baseY := bounds.Y + bounds.Height - 4
	barW := float32(34)
	gap := float32(18)

	drawBar := func(x float32, val int64, col woxui.Color) {
		h := max(float32(4), (float32(val)/float32(maxVal))*(bounds.Height-12)) * p
		list.FillRoundedRect(woxui.Rect{X: x, Y: baseY - h, Width: barW, Height: h}, 4, col)
	}

	list.FillRect(woxui.Rect{X: bounds.X, Y: baseY, Width: barW*2 + gap + 12, Height: 1}, colorHairline)
	drawBar(bounds.X+4, spikeCount, colorAmber)
	drawBar(bounds.X+4+barW+gap, afterCount, colorWithAlpha(colorTextPrimary, 80))
}

// paintAllYearChain draws 12 connected amber dots symbolizing every month of the year.
func paintAllYearChain(list *woxui.DisplayList, bounds woxui.Rect, progress float32) {
	if bounds.Width <= 40 || bounds.Height <= 16 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	cy := bounds.Y + bounds.Height*0.5
	pad := float32(8)
	span := bounds.Width - pad*2
	if span <= 0 {
		return
	}
	list.FillRoundedRect(woxui.Rect{X: bounds.X + pad, Y: cy - 1, Width: span * p, Height: 2}, 1, colorWithAlpha(colorAmber, 110))
	for i := 0; i < 12; i++ {
		frac := float32(i) / 11
		if p < frac*0.92 {
			continue
		}
		cx := bounds.X + pad + span*frac
		list.FillRoundedRect(woxui.Rect{X: cx - 4.5, Y: cy - 4.5, Width: 9, Height: 9}, 4.5, colorAmber)
	}
}

// paintShiftFrequencyBars animates two rising bar groups comparing early vs late daily averages.
func paintShiftFrequencyBars(list *woxui.DisplayList, bounds woxui.Rect, earlyAvg, lateAvg float64, progress float32) {
	if bounds.Width <= 40 || bounds.Height <= 24 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	maxV := math.Max(1, math.Max(earlyAvg, lateAvg))
	baseY := bounds.Y + bounds.Height - 4
	list.FillRect(woxui.Rect{X: bounds.X, Y: baseY, Width: bounds.Width, Height: 1}, colorHairline)

	drawGroup := func(startX float32, ratio float32, col woxui.Color, delay float32) {
		gt := easeOutCubic(clamp01((progress - delay) / (1 - delay)))
		heights := []float32{0.68, 0.9, 1.0, 0.78}
		for i, hf := range heights {
			h := max(float32(4), ratio*hf*(bounds.Height-14)) * gt
			x := startX + float32(i)*14
			list.FillRoundedRect(woxui.Rect{X: x, Y: baseY - h, Width: 9, Height: h}, 3, col)
		}
	}

	earlyRatio := float32(earlyAvg / maxV)
	lateRatio := float32(lateAvg / maxV)
	drawGroup(bounds.X, earlyRatio, colorWithAlpha(colorTextPrimary, 145), 0.0)

	// Arrow divider between early and late groups.
	midX := bounds.X + 86
	midY := baseY - max(float32(18), (bounds.Height-16)*0.42)
	list.FillRoundedRect(woxui.Rect{X: midX, Y: midY, Width: 26 * p, Height: 2}, 1, colorWithAlpha(colorAmber, 160))

	drawGroup(bounds.X+134, lateRatio, colorAmber, 0.18)
}

// paintShiftReturnerTimeline draws a broken timeline segment across the silent gap that relights on return.
func paintShiftReturnerTimeline(list *woxui.DisplayList, bounds woxui.Rect, progress float32) {
	if bounds.Width <= 80 || bounds.Height <= 24 {
		return
	}
	cy := bounds.Y + bounds.Height*0.5
	seg1End := bounds.X + bounds.Width*0.32
	seg2Start := bounds.X + bounds.Width*0.68
	endX := bounds.X + bounds.Width

	// Before gap (solid muted white).
	p1 := easeOutCubic(clamp01(progress / 0.35))
	list.FillRoundedRect(woxui.Rect{X: bounds.X, Y: cy - 1.5, Width: (seg1End - bounds.X) * p1, Height: 3}, 1.5, colorWithAlpha(colorTextPrimary, 175))
	if p1 > 0.9 {
		list.FillRoundedRect(woxui.Rect{X: seg1End - 4, Y: cy - 4, Width: 8, Height: 8}, 4, colorWithAlpha(colorTextPrimary, 210))
	}

	// Silent gap dashes.
	if progress > 0.25 {
		pGap := clamp01((progress - 0.25) / 0.35)
		for x := seg1End + 12; x < seg2Start-10; x += 14 {
			list.FillRoundedRect(woxui.Rect{X: x, Y: cy - 1, Width: 6, Height: 2}, 1, colorWithAlpha(colorTextPrimary, uint8(45*pGap)))
		}
	}

	// Return beacon and relit amber line.
	if progress > 0.52 {
		p2 := easeOutCubic(clamp01((progress - 0.52) / 0.48))
		ringR := float32(7) + (1-p2)*6
		list.StrokeRoundedRect(woxui.Rect{X: seg2Start - ringR, Y: cy - ringR, Width: ringR * 2, Height: ringR * 2}, ringR, 1.5, colorWithAlpha(colorAmber, uint8(190*p2)))
		list.FillRoundedRect(woxui.Rect{X: seg2Start - 4.5, Y: cy - 4.5, Width: 9, Height: 9}, 4.5, colorAmber)
		list.FillRoundedRect(woxui.Rect{X: seg2Start, Y: cy - 1.5, Width: (endX - seg2Start) * p2, Height: 3}, 1.5, colorAmber)
	}
}

// paintShiftNewcomerDots draws a growing horizontal stream of light dots starting from day one.
func paintShiftNewcomerDots(list *woxui.DisplayList, bounds woxui.Rect, totalOpens int64, progress float32) {
	if bounds.Width <= 40 || bounds.Height <= 20 {
		return
	}
	cy := bounds.Y + bounds.Height*0.5
	count := 18
	if totalOpens > 0 && totalOpens < 18 {
		count = max(6, int(totalOpens))
	}
	step := (bounds.Width - 16) / float32(max(1, count-1))
	for i := 0; i < count; i++ {
		frac := float32(i) / float32(max(1, count-1))
		if progress < frac*0.85 {
			continue
		}
		dt := easeOutCubic(clamp01((progress - frac*0.85) / 0.25))
		r := (float32(2.2) + frac*3.2) * dt
		cx := bounds.X + 8 + float32(i)*step
		col := lerpColor(colorWithAlpha(colorTextPrimary, 140), colorAmber, frac)
		list.FillRoundedRect(woxui.Rect{X: cx - r, Y: cy - r, Width: r * 2, Height: r * 2}, r, col)
	}
}

// paintShiftFocusedBar renders a clean animated proportion bar showing app-launch focus.
func paintShiftFocusedBar(list *woxui.DisplayList, bounds woxui.Rect, focusedPct int, progress float32) {
	if bounds.Width <= 40 || bounds.Height <= 16 {
		return
	}
	p := easeOutCubic(clamp01(progress))
	pct := float32(focusedPct) / 100
	if pct < 0 {
		pct = 0
	} else if pct > 1 {
		pct = 1
	}
	barH := float32(10)
	y := bounds.Y + (bounds.Height-barH)*0.5
	list.FillRoundedRect(woxui.Rect{X: bounds.X, Y: y, Width: bounds.Width, Height: barH}, 5, colorTrackBg)
	fillW := max(float32(8), bounds.Width*pct*p)
	list.FillRoundedRect(woxui.Rect{X: bounds.X, Y: y, Width: fillW, Height: barH}, 5, colorAmber)
}

// paintShiftSteadyWave draws a calm, continuous trajectory across the year's weekly rhythm.
func paintShiftSteadyWave(list *woxui.DisplayList, bounds woxui.Rect, weeks [52]int64, progress float32) {
	if bounds.Width <= 40 || bounds.Height <= 24 {
		return
	}
	var maxW int64 = 1
	for _, w := range weeks {
		if w > maxW {
			maxW = w
		}
	}
	p := easeOutCubic(clamp01(progress))
	midY := bounds.Y + bounds.Height*0.58
	step := bounds.Width / 51
	activeEnd := int(p * 51)
	var prev woxui.Point
	hasPrev := false
	for i := 0; i <= activeEnd && i < 52; i++ {
		ratio := float32(weeks[i]) / float32(maxW)
		if weeks[i] == 0 {
			ratio = 0.08
		}
		pt := woxui.Point{
			X: bounds.X + float32(i)*step,
			Y: midY - ratio*(bounds.Height*0.42),
		}
		if hasPrev {
			col := colorWithAlpha(colorAmber, 185)
			drawThickSegment(list, prev, pt, 2.2, col)
		}
		prev = pt
		hasPrev = true
	}
}

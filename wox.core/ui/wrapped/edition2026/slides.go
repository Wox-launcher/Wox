package edition2026

import (
	"fmt"
	"math"
	"strings"
	"time"
	"wox/common"
	"wox/common/icons"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/wrapped"
)

func staggerAlpha(elapsed time.Duration, delayMs int, durMs int) float32 {
	t := float32(elapsed-time.Duration(delayMs)*time.Millisecond) / float32(time.Duration(durMs)*time.Millisecond)
	return easeOutCubic(clamp01(t))
}

func countUpInt64(target int64, elapsed time.Duration, delayMs int, durMs int) int64 {
	t := easeOutCubic(clamp01(float32(elapsed-time.Duration(delayMs)*time.Millisecond) / float32(time.Duration(durMs)*time.Millisecond)))
	return int64(float64(target) * float64(t))
}

func formatComma(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, ',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return string(out)
}

func shortMonthDay(date string) string {
	if len(date) >= 5 {
		return date[5:]
	}
	return date
}

func (s *session) trFmt(key string, kv ...string) string {
	return strings.NewReplacer(kv...).Replace(s.tr(key))
}

func firstRuneUpper(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return strings.ToUpper(string(r))
	}
	return "?"
}

func formatMinuteOfDay(m int) string {
	if m < 0 {
		m = 0
	}
	m = m % (24 * 60)
	return fmt.Sprintf("%02d:%02d", m/60, m%60)
}

func (s *session) iconBadge(img *woxui.Image, fallbackChar string, size float32, accent bool) woxwidget.Widget {
	if !s.privacyMode && img != nil {
		return woxwidget.Clip{
			SizeToChild: true,
			Child: woxwidget.Image{
				Source: img,
				Width:  size,
				Height: size,
				Fit:    woxwidget.ImageFitContain,
			},
		}
	}
	bg := colorSurface
	txtCol := colorTextMuted
	if !s.privacyMode && accent {
		txtCol = colorAmber
	}
	label := fallbackChar
	if s.privacyMode || label == "" {
		label = "·"
	}
	return woxwidget.Container{
		Width:       size,
		Height:      size,
		Radius:      5,
		Color:       bg,
		BorderWidth: 1,
		BorderColor: colorHairline,
		Child: woxwidget.Align{
			Horizontal: 0.5, Vertical: 0.5,
			Child: woxwidget.Text{
				Value: label,
				Style: woxui.TextStyle{Size: max(10, size*0.52), Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace},
				Color: txtCol,
			},
		},
	}
}

// ---------------------------------------------------------------------------
// 00 · Cover (with Seamless Launcher Flight + Time Capsule beat)
// ---------------------------------------------------------------------------
func (s *session) buildSlide00Cover(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	if !s.capsuleDismissed && strings.TrimSpace(r.PreviousYearNote) != "" {
		return woxwidget.Container{
			Width:   width,
			Height:  height,
			Padding: woxwidget.Insets{Left: 56, Right: 56, Top: 48, Bottom: 48},
			Child: woxwidget.Flex{
				Axis:              woxwidget.Vertical,
				MainAxisAlignment: woxwidget.MainAxisCenter,
				Gap:               18,
				Children: []woxwidget.Widget{
					woxwidget.Text{
						Value: s.tr("i18n:ui_wrapped_capsule_eyebrow"),
						Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace},
						Color: colorAmber,
					},
					woxwidget.Text{
						Value: fmt.Sprintf("“%s”", r.PreviousYearNote),
						Style: woxui.TextStyle{Size: 28, Weight: woxui.FontWeightSemibold},
						Color: colorTextPrimary,
					},
					woxwidget.Text{
						Value: fmt.Sprintf("—— %s", r.PreviousYearNoteDate),
						Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace},
						Color: colorTextMuted,
					},
				},
			},
		}
	}

	// Phase 1: Launcher proxy search bar flight (0..700ms) & brief settle (700..950ms)
	// Phase 2: Mechanical split-flap flip into welcome message (950..2250ms)
	// Phase 3: Calm linger on welcome message (2250..3850ms) & fade-out (3850..4350ms)
	// Phase 4: Cover editorial reveal (4200..5200ms)
	showHandoff := !s.handoffPlayed
	flightT := easeOutCubic(clamp01(float32(elapsed) / float32(700*time.Millisecond)))
	barVisible := showHandoff && elapsed < 4350*time.Millisecond
	revealStart := 4200
	coverFadeDur := 500
	opensDelay := 100
	opensDur := 700
	if !showHandoff {
		revealStart = 0
		coverFadeDur = 260
		opensDelay = 40
		opensDur = 480
	}

	var children []woxwidget.StackChild

	// Cover editorial layer
	coverAlpha := staggerAlpha(elapsed, revealStart, coverFadeDur)
	if !r.Eligible {
		children = append(children, woxwidget.StackChild{
			StretchWidth:  true,
			StretchHeight: true,
			Child: woxwidget.Opacity{
				Value: coverAlpha,
				Child: woxwidget.Container{
					Padding: woxwidget.Insets{Left: 56, Right: 56, Top: 44, Bottom: 40},
					Child: woxwidget.Flex{
						Axis:              woxwidget.Vertical,
						MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
						Children: []woxwidget.Widget{
							woxwidget.Text{Value: fmt.Sprintf("WOX · %d", r.Year), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
							woxwidget.Flex{
								Axis: woxwidget.Vertical,
								Gap:  12,
								Children: []woxwidget.Widget{
									woxwidget.Text{Value: fmt.Sprintf("%d.", r.Year), Style: woxui.TextStyle{Size: 64, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
									woxwidget.Text{Value: s.tr("i18n:ui_wrapped_not_enough_data"), Style: woxui.TextStyle{Size: 18}, Color: colorTextMuted},
								},
							},
							woxwidget.Text{Value: s.tr("i18n:ui_wrapped_see_you_next_year"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
						},
					},
				},
			},
		})
	} else {
		opensCount := countUpInt64(r.TotalOpens, elapsed, revealStart+opensDelay, opensDur)
		opensText := strings.ReplaceAll(s.tr("i18n:ui_wrapped_cover_opens"), "{count}", formatComma(opensCount))

		children = append(children, woxwidget.StackChild{
			StretchWidth:  true,
			StretchHeight: true,
			Child: woxwidget.Opacity{
				Value: coverAlpha,
				Child: woxwidget.Container{
					Padding: woxwidget.Insets{Left: 56, Right: 56, Top: 40, Bottom: 36},
					Child: woxwidget.Flex{
						Axis:              woxwidget.Vertical,
						MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
						Children: []woxwidget.Widget{
							woxwidget.Flex{
								Axis:              woxwidget.Horizontal,
								MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
								Children: []woxwidget.Widget{
									woxwidget.Text{Value: fmt.Sprintf("WOX · %d", r.Year), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
									woxwidget.Text{Value: fmt.Sprintf("JAN — DEC %d", r.Year), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
								},
							},
							woxwidget.Flex{
								Axis: woxwidget.Vertical,
								Gap:  14,
								Children: []woxwidget.Widget{
									woxwidget.Flex{
										Axis:               woxwidget.Horizontal,
										CrossAxisAlignment: woxwidget.CrossAxisEnd,
										Children: []woxwidget.Widget{
											woxwidget.Text{Value: fmt.Sprintf("%d", r.Year), Style: woxui.TextStyle{Size: 72, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
											woxwidget.Text{Value: ".", Style: woxui.TextStyle{Size: 72, Weight: woxui.FontWeightSemibold}, Color: colorAmber},
										},
									},
									woxwidget.Container{Width: min(float32(540), width-112), Height: 1, Color: colorHairline},
									woxwidget.Text{Value: opensText, Style: woxui.TextStyle{Size: 22, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
									woxwidget.Text{Value: s.tr("i18n:ui_wrapped_cover_sub"), Style: woxui.TextStyle{Size: 15}, Color: colorTextMuted},
								},
							},
							woxwidget.Flex{
								Axis:              woxwidget.Horizontal,
								MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
								Children: []woxwidget.Widget{
									woxwidget.Text{Value: s.tr("i18n:ui_wrapped_cover_hint"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
									woxwidget.Text{Value: fmt.Sprintf("%d DAYS", r.ActiveDays), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
								},
							},
						},
					},
				},
			},
		})
	}

	// Flying Launcher Search Bar Proxy Overlay (0..4350ms)
	if barVisible {
		geo := s.deps.Handoff
		curX := geo.Start.X + (geo.Target.X-geo.Start.X)*flightT
		curY := geo.Start.Y + (geo.Target.Y-geo.Start.Y)*flightT
		curW := geo.Start.Width + (geo.Target.Width-geo.Start.Width)*flightT
		curH := geo.Start.Height + (geo.Target.Height-geo.Start.Height)*flightT

		startBg := parseHexColor(s.deps.Origin.QueryBgHex, colorSurface)
		startTxt := parseHexColor(s.deps.Origin.QueryTextHex, colorTextPrimary)
		curBg := lerpColor(startBg, colorSurface, flightT)
		curTxt := lerpColor(startTxt, colorTextPrimary, flightT)

		barAlpha := float32(1)
		liftY := float32(0)
		if elapsed > 3850*time.Millisecond {
			outT := easeOutCubic(clamp01(float32(elapsed-3850*time.Millisecond) / float32(500*time.Millisecond)))
			barAlpha = 1 - outT
			liftY = -14 * outT
		}

		yearStr := fmt.Sprintf("%d", r.Year)
		fromText := strings.TrimSpace(s.deps.Origin.QueryText)
		if fromText == "" {
			fromText = yearStr
		}
		toText := s.trFmt("i18n:ui_wrapped_handoff_welcome", "{year}", yearStr)

		woxIconImg := s.resolveIcon(icons.Get(icons.BrandWox), "brand:wox", 26)
		var iconWidget woxwidget.Widget
		if woxIconImg != nil {
			iconWidget = woxwidget.Image{
				Source: woxIconImg,
				Width:  26,
				Height: 26,
				Fit:    woxwidget.ImageFitContain,
			}
		} else {
			iconWidget = s.iconBadge(nil, "W", 26, false)
		}

		children = append(children, woxwidget.StackChild{
			Left: curX,
			Top:  curY + liftY,
			Child: woxwidget.Opacity{
				Value: barAlpha,
				Child: woxwidget.Container{
					Width:       curW,
					Height:      curH,
					Radius:      12,
					Color:       curBg,
					BorderWidth: 1,
					BorderColor: colorWithAlpha(colorTextPrimary, 45),
					Padding:     woxwidget.Insets{Left: 18, Right: 18},
					Child: woxwidget.Align{
						Horizontal: 0, Vertical: 0.5,
						Child: woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							CrossAxisAlignment: woxwidget.CrossAxisCenter,
							Gap:                14,
							Children: []woxwidget.Widget{
								iconWidget,
								s.buildSplitFlapText(fromText, toText, yearStr, elapsed, curTxt),
							},
						},
					},
				},
			},
		})
	}

	return woxwidget.Stack{
		Width:    width,
		Height:   height,
		Children: children,
	}
}

func (s *session) buildSplitFlapText(fromText, toText, yearStr string, elapsed time.Duration, curTxt woxui.Color) woxwidget.Widget {
	if elapsed < 900*time.Millisecond {
		return woxwidget.Text{
			Value: fromText,
			Style: woxui.TextStyle{Size: 19, Family: woxui.FontFamilyMonospace},
			Color: curTxt,
		}
	}

	fromRunes := []rune(fromText)
	toRunes := []rune(toText)
	n := len(toRunes)
	if n == 0 {
		return woxwidget.Container{Width: 1, Height: 30}
	}

	const tileH float32 = 30
	yearStart := strings.Index(toText, yearStr)
	yearRuneStart, yearRuneEnd := -1, -1
	if yearStart >= 0 {
		yearRuneStart = len([]rune(toText[:yearStart]))
		yearRuneEnd = yearRuneStart + len([]rune(yearStr))
	}

	tileAlpha := uint8(255 * clamp01(float32(elapsed-900*time.Millisecond)/float32(150*time.Millisecond)))
	slotStep := 55 * time.Millisecond
	if n > 1 && time.Duration(n-1)*slotStep > 820*time.Millisecond {
		slotStep = 820 * time.Millisecond / time.Duration(n-1)
	}
	const slotDur = 420 * time.Millisecond
	scrambleGlyphs := []rune("W0X26·★+-/ABCDEFGHIJKLMNOPQRSTUVWXYZ")

	tiles := make([]woxwidget.Widget, 0, n)
	for i, targetRune := range toRunes {
		if targetRune == ' ' {
			tiles = append(tiles, woxwidget.Container{Width: 8, Height: tileH})
			continue
		}

		tileW := float32(16)
		if targetRune > 127 {
			tileW = 24
		}

		startRune := rune(' ')
		if i < len(fromRunes) {
			startRune = fromRunes[i]
		}

		slotStart := 950*time.Millisecond + time.Duration(i)*slotStep
		shownRune := targetRune
		scaleY := float32(1)
		glyphColor := curTxt
		isYearSlot := yearRuneStart >= 0 && i >= yearRuneStart && i < yearRuneEnd

		if elapsed < slotStart {
			shownRune = startRune
		} else if elapsed < slotStart+slotDur {
			localT := float32(elapsed-slotStart) / float32(slotDur)
			stepIdx := min(2, int(localT*3))
			stepT := localT*3 - float32(stepIdx)
			scaleY = max(float32(0.08), float32(math.Abs(math.Cos(float64(stepT)*math.Pi))))

			midA := scrambleGlyphs[(i*7+3)%len(scrambleGlyphs)]
			midB := scrambleGlyphs[(i*13+9)%len(scrambleGlyphs)]
			switch stepIdx {
			case 0:
				if stepT < 0.5 {
					shownRune = startRune
				} else {
					shownRune = midA
				}
			case 1:
				if stepT < 0.5 {
					shownRune = midA
				} else {
					shownRune = midB
				}
			default:
				if stepT < 0.5 {
					shownRune = midB
				} else {
					shownRune = targetRune
					glyphColor = colorAmber
				}
			}
		} else if isYearSlot {
			glyphColor = colorAmber
		}

		glyphStr := ""
		if shownRune != ' ' {
			glyphStr = string(shownRune)
		}

		tiles = append(tiles, woxwidget.Clip{
			Width:  tileW,
			Height: tileH,
			Child: woxwidget.Container{
				Width:       tileW,
				Height:      tileH,
				Radius:      5,
				Color:       woxui.Color{R: 0x24, G: 0x24, B: 0x2C, A: tileAlpha},
				BorderWidth: 1,
				BorderColor: woxui.Color{R: 0x3A, G: 0x3A, B: 0x46, A: tileAlpha},
				Child: woxwidget.Stack{
					Width:  tileW,
					Height: tileH,
					Children: []woxwidget.StackChild{
						{
							StretchWidth:  true,
							StretchHeight: true,
							Child: woxwidget.Transform{
								Matrix: woxui.TranslationTransform(0, -tileH/2).Then(woxui.ScaleTransform(1, scaleY)).Then(woxui.TranslationTransform(0, tileH/2)),
								Child: woxwidget.Align{
									Horizontal: 0.5, Vertical: 0.5,
									Child: woxwidget.Text{
										Value: glyphStr,
										Style: woxui.TextStyle{Size: 15, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace},
										Color: glyphColor,
									},
								},
							},
						},
						{
							Left: 0,
							Top:  tileH / 2,
							Child: woxwidget.Container{
								Width:  tileW,
								Height: 1,
								Color:  colorWithAlpha(colorCanvas, uint8(float32(210)*float32(tileAlpha)/255)),
							},
						},
					},
				},
			},
		})
	}

	return woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Gap:                2.5,
		Children:           tiles,
	}
}

// ---------------------------------------------------------------------------
// 01 · Days We Met
// ---------------------------------------------------------------------------
func (s *session) buildSlide01Days(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	daysCount := countUpInt64(int64(r.ActiveDays), elapsed, 40, 420)
	sweepProgress := clamp01(float32(elapsed-100*time.Millisecond) / float32(780*time.Millisecond))

	subLine := s.trFmt("i18n:ui_wrapped_days_sub",
		"{days}", fmt.Sprintf("%d", r.ActiveDays),
		"{streak}", fmt.Sprintf("%d", r.LongestStreak),
	)

	heatmapW := width - 88
	heatmapH := float32(138)

	var milestoneDate string
	if r.Milestone.Valid {
		milestoneDate = r.Milestone.Timestamp.Format("2006-01-02")
	}

	callouts := make([]woxwidget.Widget, 0, 3)
	if r.BusiestDay.Count > 0 {
		detail := s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(r.BusiestDay.Count))
		if r.BusiestDay.Multiplier >= 1.5 {
			detail = s.trFmt("i18n:ui_wrapped_busiest_mult",
				"{detail}", detail,
				"{mult}", fmt.Sprintf("%.1f", r.BusiestDay.Multiplier),
			)
		}
		callouts = append(callouts, s.calloutBlock(r.BusiestDay.Date, detail, true, staggerAlpha(elapsed, 620, 260)))
	}
	if r.QuietGap.Valid {
		callouts = append(callouts, s.calloutBlock(
			fmt.Sprintf("%s ~ %s", shortMonthDay(r.QuietGap.StartDate), shortMonthDay(r.QuietGap.EndDate)),
			s.trFmt("i18n:ui_wrapped_quiet_gap", "{days}", fmt.Sprintf("%d", r.QuietGap.Days)),
			false,
			staggerAlpha(elapsed, 700, 260),
		))
	}
	if r.Milestone.Valid {
		target := r.Milestone.ActionName
		if r.Milestone.AppName != "" {
			target = r.Milestone.AppName
		}
		mBody := s.trFmt("i18n:ui_wrapped_milestone_desc",
			"{time}", r.Milestone.Timestamp.Format("01-02 15:04"),
			"{target}", target,
		)
		callouts = append(callouts, s.calloutBlock(
			fmt.Sprintf("#%s", formatComma(r.Milestone.Number)),
			mBody,
			false,
			staggerAlpha(elapsed, 780, 260),
		))
	}

	hoverInfo := s.tr("i18n:ui_wrapped_heatmap_hover_hint")
	hoverColor := colorTextMuted
	if s.hoverText != "" {
		hoverInfo = s.hoverText
		hoverColor = colorAmber
	}

	monthLabels := []string{"JAN", "MAR", "MAY", "JUL", "SEP", "NOV", "DEC"}
	monthWidgets := make([]woxwidget.Widget, 0, len(monthLabels))
	for _, m := range monthLabels {
		monthWidgets = append(monthWidgets, woxwidget.Text{
			Value: m,
			Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace},
			Color: colorTextMuted,
		})
	}

	return woxwidget.Container{
		Width:   width,
		Height:  height,
		Padding: woxwidget.Insets{Left: 44, Right: 44, Top: 34, Bottom: 28},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  8,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_01_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							CrossAxisAlignment: woxwidget.CrossAxisEnd,
							Gap:                16,
							Children: []woxwidget.Widget{
								woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_days_headline", "{days}", fmt.Sprintf("%d", daysCount)), Style: woxui.TextStyle{Size: 48, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
								woxwidget.Text{Value: subLine, Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
							},
						},
					},
				},
				woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  8,
					Children: []woxwidget.Widget{
						woxwidget.Container{
							Width: heatmapW,
							Child: woxwidget.Flex{
								Axis:              woxwidget.Horizontal,
								MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
								Children:          monthWidgets,
							},
						},
						woxwidget.Gesture{
							ID: "wrapped-heatmap",
							OnPointerObserve: func(ev woxui.PointerEvent) {
								idx := hitTestHeatmap(woxui.Rect{Width: heatmapW, Height: heatmapH}, len(r.Days), ev.Position)
								if idx != s.hoveredDayIdx {
									s.hoveredDayIdx = idx
									if idx >= 0 && idx < len(r.Days) {
										d := r.Days[idx]
										s.hoverText = s.formatDayHover(d)
									} else {
										s.hoverText = ""
									}
									s.invalidate()
								}
							},
							OnHover: func(inside bool) {
								if !inside && s.hoveredDayIdx != -1 {
									s.hoveredDayIdx = -1
									s.hoverText = ""
									s.invalidate()
								}
							},
							Child: woxwidget.PaintOverlay{
								Child: woxwidget.Container{Width: heatmapW, Height: heatmapH},
								Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
									paintHeatmap(list, bounds, r.Days, r.BusiestDay.Date, milestoneDate, r.QuietGap, sweepProgress, s.hoveredDayIdx)
								},
							},
						},
						woxwidget.Text{Value: hoverInfo, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: hoverColor},
					},
				},
				woxwidget.Container{
					Width:          heatmapW,
					TopBorderWidth: 1,
					TopBorderColor: colorHairline,
					Padding:        woxwidget.Insets{Top: 14},
					Child: woxwidget.Flex{
						Axis:     woxwidget.Horizontal,
						Gap:      24,
						Children: callouts,
					},
				},
			},
		},
	}
}

func (s *session) formatDayHover(d wrapped.DayBucket) string {
	if d.Count == 0 {
		return s.trFmt("i18n:ui_wrapped_day_count",
			"{date}", shortMonthDay(d.Date),
			"{count}", "0",
		)
	}
	parts := []string{s.trFmt("i18n:ui_wrapped_day_count",
		"{date}", shortMonthDay(d.Date),
		"{count}", fmt.Sprintf("%d", d.Count),
	)}
	if d.TopAppName != "" {
		parts = append(parts, d.TopAppName)
	}
	if d.TopPluginName != "" {
		parts = append(parts, d.TopPluginName)
	}
	return strings.Join(parts, " · ")
}

func (s *session) calloutBlock(title, body string, accent bool, alpha float32) woxwidget.Widget {
	tCol := colorTextPrimary
	if accent {
		tCol = colorAmber
	}
	return woxwidget.Expanded{
		Flex: 1,
		Child: woxwidget.Opacity{
			Value: alpha,
			Child: woxwidget.Flex{
				Axis: woxwidget.Vertical,
				Gap:  4,
				Children: []woxwidget.Widget{
					woxwidget.Text{Value: title, Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: tCol},
					woxwidget.TextBlock{Value: body, Width: 260, MinLineHeight: 19, MaxLines: 2, Style: woxui.TextStyle{Size: 13}, Color: colorTextMuted},
				},
			},
		},
	}
}

// ---------------------------------------------------------------------------
// 02 · Your Day
// ---------------------------------------------------------------------------
func (s *session) buildSlide02Clock(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	leftW := width * 0.56
	rightW := width - leftW
	barProgress := clamp01(float32(elapsed-120*time.Millisecond) / float32(650*time.Millisecond))

	peakStr := "--:--"
	if r.PeakHour >= 0 {
		peakStr = fmt.Sprintf("%02d:00", r.PeakHour)
	}

	hourHover := s.tr("i18n:ui_wrapped_hour_hover_hint")
	hourHoverColor := colorTextMuted
	if s.hoveredHour >= 0 && s.hoveredHour < 24 {
		hb := r.Hours[s.hoveredHour]
		parts := []string{s.trFmt("i18n:ui_wrapped_hour_count",
			"{hour}", fmt.Sprintf("%02d:00", hb.Hour),
			"{count}", fmt.Sprintf("%d", hb.Count),
		)}
		if hb.TopAppName != "" {
			parts = append(parts, hb.TopAppName)
		}
		if hb.TopPluginName != "" {
			parts = append(parts, hb.TopPluginName)
		}
		hourHover = strings.Join(parts, " · ")
		hourHoverColor = colorAmber
	}

	chartW := leftW - 72
	chartH := float32(185)

	leftPane := woxwidget.Container{
		Width:            leftW,
		Height:           height,
		RightBorderWidth: 1,
		RightBorderColor: colorHairline,
		Padding:          woxwidget.Insets{Left: 40, Right: 32, Top: 34, Bottom: 28},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  8,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_02_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.Text{Value: peakStr, Style: woxui.TextStyle{Size: 48, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_clock_sub"), Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
					},
				},
				woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  8,
					Children: []woxwidget.Widget{
						woxwidget.Gesture{
							ID: "wrapped-hourly-bars",
							OnPointerObserve: func(ev woxui.PointerEvent) {
								if chartW <= 0 {
									return
								}
								h := int(ev.Position.X / (chartW / 24))
								if h < 0 || h >= 24 {
									h = -1
								}
								if h != s.hoveredHour {
									s.hoveredHour = h
									s.invalidate()
								}
							},
							OnHover: func(inside bool) {
								if !inside && s.hoveredHour != -1 {
									s.hoveredHour = -1
									s.invalidate()
								}
							},
							Child: woxwidget.PaintOverlay{
								Child: woxwidget.Container{Width: chartW, Height: chartH},
								Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
									paintHourlyBars(list, bounds, r.Hours, r.PeakHour, barProgress, s.hoveredHour)
								},
							},
						},
						woxwidget.Container{
							Width: chartW,
							Child: woxwidget.Flex{
								Axis:              woxwidget.Horizontal,
								MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
								Children: []woxwidget.Widget{
									woxwidget.Text{Value: "00:00", Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
									woxwidget.Text{Value: "06:00", Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
									woxwidget.Text{Value: "12:00", Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
									woxwidget.Text{Value: "18:00", Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
									woxwidget.Text{Value: "23:00", Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
								},
							},
						},
					},
				},
				woxwidget.Text{Value: hourHover, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: hourHoverColor},
			},
		},
	}

	// Right pane: Workday vs Weekend + Bauhaus Sunrise, Bed+Moon, Desk Lamp
	ww := r.WorkdayWeekend
	wdTime, weTime := "--:--", "--:--"
	diffText := s.tr("i18n:ui_wrapped_clock_lamp_fallback")
	if ww.HasComparison {
		wdTime = formatMinuteOfDay(ww.WorkdayFirstMinute)
		weTime = formatMinuteOfDay(ww.WeekendFirstMinute)
		if ww.DiffMinutes >= 20 {
			diffText = strings.ReplaceAll(s.tr("i18n:ui_wrapped_clock_later"), "{mins}", fmt.Sprintf("%d", ww.DiffMinutes))
		} else if ww.DiffMinutes <= -20 {
			diffText = strings.ReplaceAll(s.tr("i18n:ui_wrapped_clock_earlier"), "{mins}", fmt.Sprintf("%d", -ww.DiffMinutes))
		}
	}

	buildAppRow := func(ref wrapped.AppRef, accent bool) woxwidget.Widget {
		if ref.Name == "" {
			return woxwidget.Text{Value: "-", Style: woxui.TextStyle{Size: 13}, Color: colorTextMuted}
		}
		img := s.resolveIcon(ref.Icon, "app:"+ref.ID, 18)
		return woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Gap:                7,
			Children: []woxwidget.Widget{
				s.iconBadge(img, firstRuneUpper(ref.Name), 18, accent),
				woxwidget.Text{Value: ref.Name, Style: woxui.TextStyle{Size: 13}, Color: colorTextMuted},
			},
		}
	}

	illuProgress := clamp01(float32(elapsed) / float32(850*time.Millisecond))
	colW := rightW / 2

	rightPane := woxwidget.Container{
		Width:  rightW,
		Height: height,
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Children: []woxwidget.Widget{
				woxwidget.Container{
					Width:             rightW,
					Height:            height * 0.68,
					BottomBorderWidth: 1,
					BottomBorderColor: colorHairline,
					Child: woxwidget.Flex{
						Axis: woxwidget.Horizontal,
						Children: []woxwidget.Widget{
							woxwidget.Container{
								Width:            colW,
								Height:           height * 0.68,
								RightBorderWidth: 1,
								RightBorderColor: colorHairline,
								Padding:          woxwidget.Insets{Left: 24, Right: 20, Top: 32, Bottom: 24},
								Child: woxwidget.Flex{
									Axis:              woxwidget.Vertical,
									MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
									Children: []woxwidget.Widget{
										woxwidget.Flex{
											Axis: woxwidget.Vertical,
											Gap:  6,
											Children: []woxwidget.Widget{
												woxwidget.Text{Value: s.tr("i18n:ui_wrapped_workday"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
												woxwidget.Text{Value: wdTime, Style: woxui.TextStyle{Size: 28, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
												buildAppRow(ww.WorkdayTopApp, false),
											},
										},
										woxwidget.PaintOverlay{
											Child: woxwidget.Container{Width: 64, Height: 54},
											Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
												paintBauhausSunrise(list, bounds, illuProgress)
											},
										},
									},
								},
							},
							woxwidget.Container{
								Width:   colW,
								Height:  height * 0.68,
								Padding: woxwidget.Insets{Left: 24, Right: 20, Top: 32, Bottom: 24},
								Child: woxwidget.Flex{
									Axis:              woxwidget.Vertical,
									MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
									Children: []woxwidget.Widget{
										woxwidget.Flex{
											Axis: woxwidget.Vertical,
											Gap:  6,
											Children: []woxwidget.Widget{
												woxwidget.Text{Value: s.tr("i18n:ui_wrapped_weekend"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
												woxwidget.Text{Value: weTime, Style: woxui.TextStyle{Size: 28, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
												buildAppRow(ww.WeekendTopApp, true),
											},
										},
										woxwidget.PaintOverlay{
											Child: woxwidget.Container{Width: 64, Height: 54},
											Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
												paintBauhausBedMoon(list, bounds, illuProgress)
											},
										},
									},
								},
							},
						},
					},
				},
				woxwidget.Container{
					Width:   rightW,
					Height:  height * 0.32,
					Padding: woxwidget.Insets{Left: 24, Right: 28},
					Child: woxwidget.Align{
						Horizontal: 0, Vertical: 0.5,
						Child: woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
							CrossAxisAlignment: woxwidget.CrossAxisCenter,
							Children: []woxwidget.Widget{
								woxwidget.TextBlock{Value: diffText, Width: rightW - 140, MinLineHeight: 20, MaxLines: 2, Style: woxui.TextStyle{Size: 14}, Color: colorTextPrimary},
								woxwidget.PaintOverlay{
									Child: woxwidget.Container{Width: 68, Height: 58},
									Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
										paintBauhausDeskLamp(list, bounds, illuProgress)
									},
								},
							},
						},
					},
				},
			},
		},
	}

	return woxwidget.Flex{
		Axis:     woxwidget.Horizontal,
		Children: []woxwidget.Widget{leftPane, rightPane},
	}
}

// ---------------------------------------------------------------------------
// 03 · Old Friends & New
// ---------------------------------------------------------------------------
func (s *session) buildSlide03Friends(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	leftW := width * 0.56
	rightW := width - leftW

	var topLaunches int64
	if len(r.TopApps) > 0 {
		topLaunches = countUpInt64(r.TopApps[0].Launches, elapsed, 40, 460)
	}

	companionText := s.trFmt("i18n:ui_wrapped_distinct_apps", "{apps}", fmt.Sprintf("%d", r.DistinctApps))
	if r.LongestCompanion != nil && len(r.TopApps) > 0 {
		companionText = s.trFmt("i18n:ui_wrapped_companion_contrast",
			"{top}", r.TopApps[0].Name,
			"{companion}", r.LongestCompanion.Name,
			"{days}", fmt.Sprintf("%d", r.LongestCompanion.ActiveDays),
		)
	} else if len(r.TopApps) > 0 {
		companionText = s.trFmt("i18n:ui_wrapped_friends_top_sub",
			"{app}", r.TopApps[0].Name,
			"{days}", fmt.Sprintf("%d", r.TopApps[0].ActiveDays),
		)
	}

	rows := make([]woxwidget.Widget, 0, len(r.TopApps))
	for i, app := range r.TopApps {
		img := s.resolveIcon(app.Icon, "app:"+app.ID, 20)
		initial := "?"
		if len(app.Name) > 0 {
			initial = strings.ToUpper(app.Name[:1])
		}
		dayCol := colorTextMuted
		if r.LongestCompanion != nil && app.ID == r.LongestCompanion.ID {
			dayCol = colorAmber
		}
		rows = append(rows, woxwidget.Container{
			BottomBorderWidth: 1,
			BottomBorderColor: colorHairline,
			Padding:           woxwidget.Insets{Top: 9, Bottom: 9},
			Child: woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Gap:                10,
						Children: []woxwidget.Widget{
							s.iconBadge(img, initial, 20, i == 0),
							woxwidget.Text{Value: app.Name, Style: woxui.TextStyle{Size: 13, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
						},
					},
					woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Gap:                18,
						Children: []woxwidget.Widget{
							woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(app.Launches)), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
							woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_days_short", "{days}", fmt.Sprintf("%d", app.ActiveDays)), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: dayCol},
						},
					},
				},
			},
		})
	}

	leftPane := woxwidget.Container{
		Width:            leftW,
		Height:           height,
		RightBorderWidth: 1,
		RightBorderColor: colorHairline,
		Padding:          woxwidget.Insets{Left: 40, Right: 32, Top: 34, Bottom: 28},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children: []woxwidget.Widget{
				func() woxwidget.Widget {
					headerChildren := []woxwidget.Widget{
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_03_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(topLaunches)), Style: woxui.TextStyle{Size: 44, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.TextBlock{Value: companionText, Width: leftW - 72, MinLineHeight: 20, MaxLines: 2, Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
					}
					if len(r.TopApps) > 0 {
						if tagKey := appCategoryTaglineKey(r.TopApps[0].Category); tagKey != "" {
							headerChildren = append(headerChildren, woxwidget.Container{
								LeftBorderWidth: 2,
								LeftBorderColor: colorAmber,
								Padding:         woxwidget.Insets{Left: 10, Top: 2, Bottom: 2},
								Child: woxwidget.TextBlock{
									Value:         s.tr(tagKey),
									Width:         leftW - 92,
									MinLineHeight: 20,
									MaxLines:      2,
									Style:         woxui.TextStyle{Size: 13},
									Color:         colorAmber,
								},
							})
						}
					}
					return woxwidget.Flex{
						Axis:     woxwidget.Vertical,
						Gap:      8,
						Children: headerChildren,
					}
				}(),
				woxwidget.Flex{
					Axis:     woxwidget.Vertical,
					Children: rows,
				},
			},
		},
	}

	rightPane := s.buildAppStoryPane(rightW, height, elapsed)

	return woxwidget.Flex{
		Axis:     woxwidget.Horizontal,
		Children: []woxwidget.Widget{leftPane, rightPane},
	}
}

func appCategoryTaglineKey(cat wrapped.AppCategory) string {
	if cat == wrapped.AppCategoryUnknown {
		return ""
	}
	return "i18n:ui_wrapped_app_vibe_" + string(cat)
}

func (s *session) buildAppStoryPane(width, height float32, elapsed time.Duration) woxwidget.Widget {
	st := s.deps.Report.AppStory
	storyTitle := s.tr("i18n:ui_wrapped_story_eyebrow")
	var headline, subline string
	var visual woxwidget.Widget

	switch st.Kind {
	case wrapped.AppStoryRankReversal:
		headline = s.trFmt("i18n:ui_wrapped_story_reversal_head",
			"{month}", fmt.Sprintf("%d", st.FirstSeen.Month()),
			"{day}", fmt.Sprintf("%d", st.FirstSeen.Day()),
			"{primary}", st.PrimaryApp.Name,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_reversal_sub",
			"{month}", fmt.Sprintf("%d", st.OvertakeMonth),
			"{secondary}", st.SecondaryApp.Name,
		)
		pImg := s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 20)
		sImg := s.resolveIcon(st.SecondaryApp.Icon, "app:"+st.SecondaryApp.ID, 20)
		chartProgress := clamp01(float32(elapsed-140*time.Millisecond) / float32(900*time.Millisecond))
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: width - 64, Height: 175},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintCrossoverChart(list, bounds, st, pImg, sImg, chartProgress)
			},
		}
	case wrapped.AppStoryInseparablePair:
		headline = s.trFmt("i18n:ui_wrapped_story_pair_head",
			"{primary}", st.PrimaryApp.Name,
			"{count}", fmt.Sprintf("%d", st.PairCount),
			"{secondary}", st.SecondaryApp.Name,
		)
		subline = s.tr("i18n:ui_wrapped_pair_sub")
		visual = woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Gap:                14,
			Children: []woxwidget.Widget{
				s.iconBadge(s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 28), "A", 28, true),
				woxwidget.Text{Value: "→", Style: woxui.TextStyle{Size: 18, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
				s.iconBadge(s.resolveIcon(st.SecondaryApp.Icon, "app:"+st.SecondaryApp.ID, 28), "B", 28, false),
			},
		}
	case wrapped.AppStoryWeekendOnly:
		headline = s.trFmt("i18n:ui_wrapped_story_weekend_head",
			"{count}", fmt.Sprintf("%d", st.TotalCount),
			"{primary}", st.PrimaryApp.Name,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_weekend_sub", "{count}", fmt.Sprintf("%d", st.WeekendCount))
		visual = s.iconBadge(s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 36), "W", 36, true)
	case wrapped.AppStoryBriefInfatuation:
		headline = s.trFmt("i18n:ui_wrapped_story_spike_head",
			"{month}", fmt.Sprintf("%d", st.SpikeMonth),
			"{count}", fmt.Sprintf("%d", st.SpikeCount),
			"{primary}", st.PrimaryApp.Name,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_spike_sub", "{count}", fmt.Sprintf("%d", st.AfterCount))
		visual = s.iconBadge(s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 36), firstRuneUpper(st.PrimaryApp.Name), 36, true)
	case wrapped.AppStoryAllYearCompanion:
		headline = s.trFmt("i18n:ui_wrapped_story_allyear_head", "{apps}", fmt.Sprintf("%d", s.deps.Report.DistinctApps))
		subline = s.trFmt("i18n:ui_wrapped_story_allyear_sub", "{primary}", st.PrimaryApp.Name)
		visual = s.iconBadge(s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 36), "A", 36, true)
	default:
		headline = s.trFmt("i18n:ui_wrapped_story_default_head", "{apps}", fmt.Sprintf("%d", s.deps.Report.DistinctApps))
		subline = s.trFmt("i18n:ui_wrapped_story_default_sub", "{count}", formatComma(s.deps.Report.TotalAppLaunches))
	}

	children := []woxwidget.Widget{
		woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  10,
			Children: []woxwidget.Widget{
				woxwidget.Text{Value: storyTitle, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
				woxwidget.TextBlock{Value: headline, Width: width - 64, MinLineHeight: 26, MaxLines: 3, Style: woxui.TextStyle{Size: 19, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
				woxwidget.TextBlock{Value: subline, Width: width - 64, MinLineHeight: 22, MaxLines: 2, Style: woxui.TextStyle{Size: 15}, Color: colorAmber},
			},
		},
	}
	if visual != nil {
		children = append(children, visual)
	}
	children = append(children, woxwidget.Container{Height: 1})

	topCategory := wrapped.AppCategoryUnknown
	if len(s.deps.Report.TopApps) > 0 {
		topCategory = s.deps.Report.TopApps[0].Category
	}

	foreground := woxwidget.Container{
		Width:   width,
		Height:  height,
		Padding: woxwidget.Insets{Left: 32, Right: 32, Top: 34, Bottom: 28},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children:          children,
		},
	}

	stackChildren := make([]woxwidget.StackChild, 0, 2)
	if st.Kind != wrapped.AppStoryRankReversal {
		illuSize := min(float32(200), min(width*0.48, height*0.42))
		illuProgress := clamp01(float32(elapsed-140*time.Millisecond) / float32(820*time.Millisecond))
		if ambientImg := s.resolveIcon(appCategoryAmbientImage(topCategory), "cat:"+string(topCategory), int(illuSize)*2); ambientImg != nil {
			stackChildren = append(stackChildren, woxwidget.StackChild{
				Left: width - illuSize - 16,
				Top:  height - illuSize - 12,
				Child: woxwidget.Opacity{
					Value: easeOutCubic(illuProgress),
					Child: woxwidget.Image{
						Source: ambientImg,
						Width:  illuSize,
						Height: illuSize,
						Fit:    woxwidget.ImageFitContain,
					},
				},
			})
		}
	}
	stackChildren = append(stackChildren, woxwidget.StackChild{
		StretchWidth:  true,
		StretchHeight: true,
		Child:         foreground,
	})

	return woxwidget.Container{
		Width:  width,
		Height: height,
		Color:  colorSoftTint,
		Child: woxwidget.Stack{
			Width:    width,
			Height:   height,
			Children: stackChildren,
		},
	}
}

// ---------------------------------------------------------------------------
// 04 · Tools You Rely On
// ---------------------------------------------------------------------------
func (s *session) buildSlide04Tools(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	leftW := width * 0.56
	rightW := width - leftW

	var maxPlug int64 = 1
	if len(r.TopPlugins) > 0 && r.TopPlugins[0].Count > 0 {
		maxPlug = r.TopPlugins[0].Count
	}

	rows := make([]woxwidget.Widget, 0, len(r.TopPlugins))
	for i, p := range r.TopPlugins {
		img := s.resolveIcon(p.Icon, "plugin:"+p.ID, 20)
		initial := "P"
		if len(p.Name) > 0 {
			initial = strings.ToUpper(p.Name[:1])
		}
		barColor := colorWithAlpha(colorTextPrimary, 140)
		txtCol := colorTextMuted
		if i == 0 {
			barColor = colorAmber
			txtCol = colorAmber
		}
		fillRatio := float32(p.Count) / float32(maxPlug)
		fillT := easeOutCubic(clamp01(float32(elapsed-time.Duration(140+i*50)*time.Millisecond) / float32(420*time.Millisecond)))
		barW := max(float32(8), (leftW-72)*fillRatio*fillT)

		rows = append(rows, woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  5,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children: []woxwidget.Widget{
						woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							CrossAxisAlignment: woxwidget.CrossAxisCenter,
							Gap:                10,
							Children: []woxwidget.Widget{
								s.iconBadge(img, initial, 20, i == 0),
								woxwidget.Text{Value: p.Name, Style: woxui.TextStyle{Size: 14}, Color: colorTextPrimary},
							},
						},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(p.Count)), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: txtCol},
					},
				},
				woxwidget.Container{
					Width:  leftW - 72,
					Height: 5,
					Radius: 2.5,
					Color:  colorTrackBg,
					Child: woxwidget.Align{
						Horizontal: 0, Vertical: 0.5,
						Child: woxwidget.Container{Width: barW, Height: 5, Radius: 2.5, Color: barColor},
					},
				},
			},
		})
	}

	leftPane := woxwidget.Container{
		Width:            leftW,
		Height:           height,
		RightBorderWidth: 1,
		RightBorderColor: colorHairline,
		Padding:          woxwidget.Insets{Left: 40, Right: 32, Top: 34, Bottom: 28},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  8,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_04_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.TextBlock{Value: s.tr("i18n:ui_wrapped_tools_title"), Width: leftW - 72, MinLineHeight: 30, MaxLines: 2, Style: woxui.TextStyle{Size: 22, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
					},
				},
				woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 14, Children: rows},
				woxwidget.Container{Height: 1},
			},
		},
	}

	ts := r.ToolStory
	var rightHeadline, rightBody string
	switch ts.Kind {
	case wrapped.ToolStoryGrowingHabit:
		rightHeadline = s.trFmt("i18n:ui_wrapped_tool_growing_head", "{plugin}", ts.PluginName)
		rightBody = s.trFmt("i18n:ui_wrapped_tool_growing_body",
			"{early}", fmt.Sprintf("%d", ts.EarlyCount),
			"{late}", fmt.Sprintf("%d", ts.LateCount),
		)
	case wrapped.ToolStoryPluginExploration:
		rightHeadline = s.trFmt("i18n:ui_wrapped_tool_explore_head", "{tried}", fmt.Sprintf("%d", ts.TriedCount))
		rightBody = s.trFmt("i18n:ui_wrapped_tool_explore_body", "{retained}", fmt.Sprintf("%d", ts.RetainedCount))
	case wrapped.ToolStoryFrequentDays:
		rightHeadline = s.trFmt("i18n:ui_wrapped_tool_days_head",
			"{days}", fmt.Sprintf("%d", ts.ActiveDays),
			"{plugin}", ts.PluginName,
		)
		rightBody = s.trFmt("i18n:ui_wrapped_tool_days_body", "{count}", formatComma(ts.LateCount))
	default:
		rightHeadline = s.tr("i18n:ui_wrapped_tools_empty_title")
		rightBody = s.tr("i18n:ui_wrapped_tools_empty_body")
	}

	rightPane := woxwidget.Container{
		Width:   rightW,
		Height:  height,
		Padding: woxwidget.Insets{Left: 36, Right: 36},
		Child: woxwidget.Align{
			Horizontal: 0, Vertical: 0.5,
			Child: woxwidget.Container{
				LeftBorderWidth: 2,
				LeftBorderColor: colorAmber,
				Padding:         woxwidget.Insets{Left: 20},
				Child: woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  12,
					Children: []woxwidget.Widget{
						woxwidget.TextBlock{Value: rightHeadline, Width: rightW - 96, MinLineHeight: 28, MaxLines: 3, Style: woxui.TextStyle{Size: 20, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
						woxwidget.TextBlock{Value: rightBody, Width: rightW - 96, MinLineHeight: 22, MaxLines: 3, Style: woxui.TextStyle{Size: 15}, Color: colorTextMuted},
					},
				},
			},
		},
	}

	return woxwidget.Flex{
		Axis:     woxwidget.Horizontal,
		Children: []woxwidget.Widget{leftPane, rightPane},
	}
}

// ---------------------------------------------------------------------------
// 05 · Dynamic Year Shift (Title & narrative adapt to user behavior)
// ---------------------------------------------------------------------------
func (s *session) buildSlide05Shift(width, height float32, elapsed time.Duration) woxwidget.Widget {
	st := s.deps.Report.ShiftStory
	var title, lead, punch string
	var visual woxwidget.Widget

	switch st.Kind {
	case wrapped.ShiftStoryLauncherToToolbox:
		title = s.tr("i18n:ui_wrapped_shift_title_changed")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_changed",
			"{early}", fmt.Sprintf("%d", st.EarlyAppRatio),
			"{late}", fmt.Sprintf("%d", st.LateAppRatio),
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_familiar")
		visual = s.buildShiftDotCompare(st.EarlyAppRatio, st.LateAppRatio, elapsed)
	case wrapped.ShiftStoryFocusedLauncher:
		title = s.tr("i18n:ui_wrapped_shift_title_unchanged")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_focused", "{pct}", fmt.Sprintf("%d", st.FocusedPercent))
		punch = s.tr("i18n:ui_wrapped_shift_punch_focused")
	case wrapped.ShiftStoryGrowingFrequency:
		title = s.tr("i18n:ui_wrapped_shift_title_more")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_more",
			"{early}", fmt.Sprintf("%.0f", st.EarlyDailyAvg),
			"{late}", fmt.Sprintf("%.0f", st.LateDailyAvg),
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_more")
	case wrapped.ShiftStoryReturner:
		title = s.tr("i18n:ui_wrapped_shift_title_return")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_return",
			"{gap}", fmt.Sprintf("%d", st.GapDays),
			"{date}", st.ReturnDate,
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_return")
	case wrapped.ShiftStoryNewcomer:
		title = s.tr("i18n:ui_wrapped_shift_title_new")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_new",
			"{date}", st.FirstDate,
			"{count}", formatComma(st.TotalOpens),
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_new")
	default:
		title = s.tr("i18n:ui_wrapped_shift_title_steady")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_steady", "{count}", formatComma(st.TotalOpens))
		punch = s.tr("i18n:ui_wrapped_shift_punch_steady")
	}

	children := []woxwidget.Widget{
		woxwidget.Text{Value: title, Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
	}
	if visual != nil {
		children = append(children, visual)
	}
	children = append(children,
		woxwidget.TextBlock{Value: lead, Width: min(float32(680), width-112), MinLineHeight: 28, MaxLines: 4, Style: woxui.TextStyle{Size: 20, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
		woxwidget.Opacity{
			Value: staggerAlpha(elapsed, 480, 320),
			Child: woxwidget.Text{Value: punch, Style: woxui.TextStyle{Size: 16}, Color: colorAmber},
		},
	)

	return woxwidget.Container{
		Width:   width,
		Height:  height,
		Padding: woxwidget.Insets{Left: 56, Right: 56},
		Child: woxwidget.Align{
			Horizontal: 0, Vertical: 0.5,
			Child: woxwidget.Flex{
				Axis:     woxwidget.Vertical,
				Gap:      20,
				Children: children,
			},
		},
	}
}

func (s *session) buildShiftDotCompare(earlyRatio, lateRatio int, elapsed time.Duration) woxwidget.Widget {
	makeRow := func(label string, appDots int, animate bool) woxwidget.Widget {
		dots := make([]woxwidget.Widget, 0, 10)
		for i := 0; i < 10; i++ {
			col := colorWithAlpha(colorTextPrimary, 190)
			if i >= appDots {
				col = colorAmber
			}
			if animate && elapsed < time.Duration(300+i*45)*time.Millisecond {
				if i < earlyRatio {
					col = colorWithAlpha(colorTextPrimary, 190)
				}
			}
			dots = append(dots, woxwidget.Container{Width: 11, Height: 11, Radius: 5.5, Color: col})
		}
		return woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Gap:                14,
			Children: []woxwidget.Widget{
				woxwidget.Container{Width: 54, Child: woxwidget.Text{Value: label, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted}},
				woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 7, Children: dots},
			},
		}
	}

	return woxwidget.Flex{
		Axis: woxwidget.Vertical,
		Gap:  10,
		Children: []woxwidget.Widget{
			makeRow(s.tr("i18n:ui_wrapped_jan"), earlyRatio, false),
			makeRow(s.tr("i18n:ui_wrapped_dec"), lateRatio, true),
		},
	}
}

// ---------------------------------------------------------------------------
// 06 · Postcard Colophon
// ---------------------------------------------------------------------------
var postcardNow = time.Now

func (s *session) postcardSignoff(now time.Time, year int) (headerRight, line1, line2, line3 string) {
	nextYearStart := time.Date(year+1, time.January, 1, 0, 0, 0, 0, now.Location())
	remaining := nextYearStart.Sub(now)
	if remaining <= 0 {
		return fmt.Sprintf("Welcome to %d.", year+1),
			s.trFmt("i18n:ui_wrapped_signoff_1_past", "{year}", fmt.Sprintf("%d", year)),
			s.trFmt("i18n:ui_wrapped_signoff_2_past", "{nextYear}", fmt.Sprintf("%d", year+1)),
			s.tr("i18n:ui_wrapped_signoff_3_past")
	}
	headerRight = fmt.Sprintf("See you in %d.", year+1)
	line1 = s.tr("i18n:ui_wrapped_signoff_1")
	line2 = s.tr("i18n:ui_wrapped_signoff_2")
	switch {
	case remaining < time.Hour:
		mins := max(1, int(math.Ceil(remaining.Minutes())))
		line3 = s.trFmt("i18n:ui_wrapped_signoff_minutes", "{mins}", fmt.Sprintf("%d", mins))
	case remaining < 24*time.Hour:
		hours := max(1, int(math.Ceil(remaining.Hours())))
		line3 = s.trFmt("i18n:ui_wrapped_signoff_hours", "{hours}", fmt.Sprintf("%d", hours))
	default:
		days := max(1, int(math.Ceil(remaining.Hours()/24)))
		line3 = s.trFmt("i18n:ui_wrapped_signoff_days", "{days}", fmt.Sprintf("%d", days))
	}
	return headerRight, line1, line2, line3
}

func (s *session) collectPostcardWallIcons() []*woxui.Image {
	if s.privacyMode {
		return nil
	}
	r := s.deps.Report
	seenKey := map[string]struct{}{}
	seenAsset := map[string]struct{}{}
	out := make([]*woxui.Image, 0, len(r.WallApps)+len(r.WallPlugins)+8)

	addItem := func(key string, img common.WoxImage) {
		if key == "" || img.ImageData == "" {
			return
		}
		if _, ok := seenKey[key]; ok {
			return
		}
		seenKey[key] = struct{}{}
		assetKey := string(img.ImageType) + ":" + img.ImageData
		if _, ok := seenAsset[assetKey]; ok {
			return
		}
		seenAsset[assetKey] = struct{}{}
		if resolved := s.resolveIcon(img, key, 24); resolved != nil {
			out = append(out, resolved)
		}
	}

	wallApps := r.WallApps
	if len(wallApps) == 0 {
		for _, a := range r.TopApps {
			wallApps = append(wallApps, wrapped.AppRef{ID: a.ID, Name: a.Name, Icon: a.Icon})
		}
	}
	wallPlugins := r.WallPlugins
	if len(wallPlugins) == 0 {
		for _, p := range r.TopPlugins {
			wallPlugins = append(wallPlugins, wrapped.AppRef{ID: p.ID, Name: p.Name, Icon: p.Icon})
		}
	}

	// Prioritize top-frequency apps first so radial center tiles showcase the user's most-used apps.
	topAppCount := min(8, len(wallApps))
	for i := 0; i < topAppCount; i++ {
		addItem("app:"+wallApps[i].ID, wallApps[i].Icon)
	}
	remApps := wallApps[topAppCount:]
	maxLen := max(len(remApps), len(wallPlugins))
	for i := 0; i < maxLen; i++ {
		if i < len(remApps) {
			addItem("app:"+remApps[i].ID, remApps[i].Icon)
		}
		if i < len(wallPlugins) {
			addItem("plugin:"+wallPlugins[i].ID, wallPlugins[i].Icon)
		}
	}
	addItem("app:"+r.WorkdayWeekend.WorkdayTopApp.ID, r.WorkdayWeekend.WorkdayTopApp.Icon)
	addItem("app:"+r.WorkdayWeekend.WeekendTopApp.ID, r.WorkdayWeekend.WeekendTopApp.Icon)
	addItem("app:"+r.AppStory.PrimaryApp.ID, r.AppStory.PrimaryApp.Icon)
	addItem("app:"+r.AppStory.SecondaryApp.ID, r.AppStory.SecondaryApp.Icon)
	return out
}

func (s *session) buildSlide06Postcard(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	opens := countUpInt64(r.TotalOpens, elapsed, 40, 460)
	fpProgress := clamp01(float32(elapsed-160*time.Millisecond) / float32(620*time.Millisecond))

	highlightText := s.formatCurrentHighlight()

	// Comedic timing on the final line
	punchAlpha := staggerAlpha(elapsed, 1180, 320)

	noteText := ""
	if s.noteController != nil {
		noteText = strings.TrimSpace(s.noteController.Text())
	}

	var bottomBand woxwidget.Widget
	if s.exporting {
		if noteText != "" {
			bottomBand = woxwidget.Container{
				Width:          width,
				TopBorderWidth: 1,
				TopBorderColor: colorHairline,
				Color:          colorSoftTint,
				Padding:        woxwidget.Insets{Left: 44, Right: 44, Top: 12, Bottom: 12},
				Child: woxwidget.Flex{
					Axis:              woxwidget.Horizontal,
					MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: fmt.Sprintf("“%s”", noteText), Style: woxui.TextStyle{Size: 13}, Color: colorTextPrimary},
						woxwidget.Text{Value: fmt.Sprintf("%d.12 · WOX", r.Year), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
					},
				},
			}
		} else {
			bottomBand = woxwidget.Container{Width: width, Height: 1}
		}
	} else {
		bottomBand = woxwidget.Container{
			Width:          width,
			TopBorderWidth: 1,
			TopBorderColor: colorHairline,
			Color:          colorSoftTint,
			Padding:        woxwidget.Insets{Left: 44, Right: 44, Top: 8, Bottom: 8},
			Child: woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Gap:                12,
						Children: []woxwidget.Widget{
							woxwidget.Text{Value: s.tr("i18n:ui_wrapped_note_prompt"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
							func() woxwidget.Widget {
								fieldW := min(float32(440), width-280)
								underlineCol := colorWithAlpha(colorAmber, 120)
								if s.noteFocus != nil && s.noteFocus.HasFocus() {
									underlineCol = colorAmber
								}
								return woxwidget.Flex{
									Axis: woxwidget.Vertical,
									Gap:  2,
									Children: []woxwidget.Widget{
										woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
											ID:          "wrapped-2027-note",
											Hint:        s.tr("i18n:ui_wrapped_note_placeholder"),
											Width:       fieldW,
											Height:      28,
											Padding:     woxwidget.Insets{Left: 2, Right: 4, Top: 4, Bottom: 4},
											Transparent: true,
											Controller:  s.noteController,
											FocusNode:   s.noteFocus,
											Window:      s.nativeWindow(),
											Theme:       editionControlTheme(),
											Style:       woxui.TextStyle{Size: 13},
											TextColor:   colorTextPrimary,
											MaxLines:    1,
											OnKey: func(event woxui.KeyEvent) bool {
												if !event.Down || event.Composing || (s.noteController != nil && s.noteController.State().Composition != "") {
													return false
												}
												if event.Key == woxui.KeyEnter || event.Key == woxui.KeyEscape || event.Key == woxui.KeyTab {
													if s.noteFocus != nil {
														s.noteFocus.Unfocus()
													}
													s.flushNote()
													s.invalidate()
													return true
												}
												return false
											},
											OnFocusChange: func(focused bool) {
												if !focused {
													s.flushNote()
												}
												s.invalidate()
											},
											OnChanged: func(_ string) {
												s.scheduleNoteSave()
											},
										}),
										woxwidget.PaintOverlay{
											Child: woxwidget.Container{Width: fieldW, Height: 2},
											Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
												paintDashedUnderline(list, bounds, underlineCol)
											},
										},
									},
								}
							}(),
						},
					},
					woxwidget.Text{Value: fmt.Sprintf("%d.12 · WOX", r.Year), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
				},
			},
		}
	}

	var highlightRow woxwidget.Widget = woxwidget.Container{Height: 1}
	if highlightText != "" {
		var switchBtn woxwidget.Widget = woxwidget.Container{Width: 1}
		if !s.exporting && len(r.Highlights) > 1 {
			switchBtn = woxwidget.Gesture{
				ID:     "wrapped-cycle-highlight",
				Cursor: woxui.PointerCursorHand,
				OnTap: func() {
					s.highlightIdx = (s.highlightIdx + 1) % len(r.Highlights)
					s.invalidate()
				},
				Child: woxwidget.Text{Value: s.tr("i18n:ui_wrapped_next_highlight"), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
			}
		}
		highlightRow = woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children: []woxwidget.Widget{
				woxwidget.TextBlock{Value: highlightText, Width: width - 190, MinLineHeight: 24, MaxLines: 2, Style: woxui.TextStyle{Size: 16, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
				switchBtn,
			},
		}
	}

	headerRight, signoff1, signoff2, signoff3 := s.postcardSignoff(postcardNow(), r.Year)
	wallIcons := s.collectPostcardWallIcons()
	wallProgress := clamp01(float32(elapsed) / float32(900*time.Millisecond))

	cardBody := woxwidget.Flex{
		Axis:              woxwidget.Vertical,
		MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
		Children: []woxwidget.Widget{
			woxwidget.Container{
				Width:   width,
				Padding: woxwidget.Insets{Left: 44, Right: 44, Top: 32, Bottom: 20},
				Child: woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  18,
					Children: []woxwidget.Widget{
						woxwidget.Flex{
							Axis:              woxwidget.Horizontal,
							MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
							Children: []woxwidget.Widget{
								woxwidget.Text{Value: fmt.Sprintf("WOX · %d", r.Year), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
								woxwidget.Text{Value: headerRight, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
							},
						},
						woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							CrossAxisAlignment: woxwidget.CrossAxisEnd,
							Gap:                12,
							Children: []woxwidget.Widget{
								woxwidget.Text{Value: formatComma(opens), Style: woxui.TextStyle{Size: 56, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
								// Compensate for line-box descender difference between 56px monospace digits and 16px body text.
								woxwidget.Container{
									Padding: woxwidget.Insets{Bottom: 10},
									Child:   woxwidget.Text{Value: s.tr("i18n:ui_wrapped_times_met"), Style: woxui.TextStyle{Size: 16}, Color: colorTextMuted},
								},
							},
						},
						woxwidget.Text{
							Value: s.trFmt("i18n:ui_wrapped_postcard_summary",
								"{days}", fmt.Sprintf("%d", r.ActiveDays),
								"{apps}", fmt.Sprintf("%d", r.DistinctApps),
								"{plugins}", fmt.Sprintf("%d", r.DistinctPlugins),
							),
							Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace},
							Color: colorTextMuted,
						},
						woxwidget.PaintOverlay{
							Child: woxwidget.Container{Width: width - 88, Height: 44},
							Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
								paintFingerprint(list, bounds, r.Weeks, fpProgress, s.hoveredWeek)
							},
						},
						highlightRow,
						woxwidget.Flex{
							Axis: woxwidget.Vertical,
							Gap:  3,
							Children: []woxwidget.Widget{
								woxwidget.Text{Value: signoff1, Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
								woxwidget.Text{Value: signoff2, Style: woxui.TextStyle{Size: 14}, Color: colorTextPrimary},
								woxwidget.Opacity{
									Value: punchAlpha,
									Child: woxwidget.Text{Value: signoff3, Style: woxui.TextStyle{Size: 14}, Color: colorAmber},
								},
							},
						},
					},
				},
			},
			bottomBand,
		},
	}

	return woxwidget.Stack{
		Width:  width,
		Height: height,
		Children: []woxwidget.StackChild{
			{
				StretchWidth:  true,
				StretchHeight: true,
				Child: woxwidget.PaintOverlay{
					Child: woxwidget.Container{Width: width, Height: height},
					Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
						paintPostcardIconWall(list, bounds, wallIcons, s.privacyMode, wallProgress)
					},
				},
			},
			{
				StretchWidth:  true,
				StretchHeight: true,
				Child:         cardBody,
			},
		},
	}
}

func (s *session) formatCurrentHighlight() string {
	hl := s.deps.Report.Highlights
	if len(hl) == 0 {
		return ""
	}
	item := hl[s.highlightIdx%len(hl)]
	primary := item.PrimaryName
	secondary := item.SecondaryName
	if s.privacyMode {
		primary = s.displayAppName(primary, 0)
		if secondary != "" {
			secondary = s.displayAppName(secondary, 1)
		}
	}
	switch item.Kind {
	case wrapped.HighlightLaunchVsCompanion:
		return s.trFmt("i18n:ui_wrapped_hl_companion",
			"{primary}", primary,
			"{secondary}", secondary,
			"{days}", fmt.Sprintf("%d", item.CountB),
		)
	case wrapped.HighlightAppStory:
		if item.MonthA > 0 {
			return s.trFmt("i18n:ui_wrapped_hl_reversal",
				"{month}", fmt.Sprintf("%d", item.MonthA),
				"{primary}", primary,
				"{secondary}", secondary,
			)
		}
		if item.CountA > 0 {
			return s.trFmt("i18n:ui_wrapped_hl_pair",
				"{primary}", primary,
				"{count}", fmt.Sprintf("%d", item.CountA),
				"{secondary}", secondary,
			)
		}
		return s.trFmt("i18n:ui_wrapped_hl_weekend_app",
			"{primary}", primary,
			"{count}", fmt.Sprintf("%d", item.CountB),
		)
	case wrapped.HighlightWorkdayWeekend:
		return s.trFmt("i18n:ui_wrapped_hl_weekend_diff", "{mins}", fmt.Sprintf("%d", item.CountA))
	case wrapped.HighlightBusiestDay:
		return s.trFmt("i18n:ui_wrapped_hl_busiest",
			"{date}", shortMonthDay(item.PrimaryName),
			"{count}", fmt.Sprintf("%d", item.CountA),
		)
	default:
		return ""
	}
}

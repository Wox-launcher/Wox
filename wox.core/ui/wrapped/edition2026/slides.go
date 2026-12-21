package edition2026

import (
	"fmt"
	"math"
	"strconv"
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

func parseDateMonthDay(date string) (month, day int, ok bool) {
	if len(date) < 10 {
		return 0, 0, false
	}
	m, err1 := strconv.Atoi(date[5:7])
	d, err2 := strconv.Atoi(date[8:10])
	if err1 != nil || err2 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, 0, false
	}
	return m, d, true
}

func (s *session) trFmt(key string, kv ...string) string {
	return strings.NewReplacer(kv...).Replace(s.tr(key))
}

func (s *session) monthName(m int) string {
	if m < 1 || m > 12 {
		return fmt.Sprintf("%d", m)
	}
	return s.tr(fmt.Sprintf("i18n:ui_wrapped_month_%d", m))
}

func (s *session) monthShort(m int) string {
	if m < 1 || m > 12 {
		return fmt.Sprintf("%d", m)
	}
	return s.tr(fmt.Sprintf("i18n:ui_wrapped_month_short_%d", m))
}

func (s *session) formatMonthDay(date string) string {
	m, d, ok := parseDateMonthDay(date)
	if !ok {
		return shortMonthDay(date)
	}
	return s.trFmt("i18n:ui_wrapped_month_day",
		"{month}", fmt.Sprintf("%d", m),
		"{day}", fmt.Sprintf("%d", d),
	)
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

func formatAvgDaily(avg float64) string {
	if avg >= 10 {
		return fmt.Sprintf("%.0f", avg)
	}
	return fmt.Sprintf("%.1f", avg)
}

func (s *session) woxBrandIcon(size float32) woxwidget.Widget {
	if img := s.resolveIcon(icons.Get(icons.BrandWox), "brand:wox", int(size)*2); img != nil {
		return woxwidget.Image{
			Source: img,
			Width:  size,
			Height: size,
			Fit:    woxwidget.ImageFitContain,
		}
	}
	return s.iconBadge(nil, "W", size, true)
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

// Reserve the navigation hint's width so longer translations can wrap beside it.
func (s *session) coverFooter() woxwidget.Widget {
	children := []woxwidget.Widget{}
	if lock := s.resolveIcon(icons.Get(icons.ActionLock), "cover:lock", 28); lock != nil {
		children = append(children, woxwidget.Opacity{
			Value: .68,
			Child: woxwidget.Image{Source: lock, Width: 14, Height: 14, Fit: woxwidget.ImageFitContain},
		})
	}
	children = append(children,
		woxwidget.Expanded{Child: woxwidget.TextBlock{
			Value:         s.tr("i18n:ui_wrapped_cover_local_stats"),
			Style:         woxui.TextStyle{Size: 12},
			Color:         colorTextMuted,
			MinLineHeight: 17,
			MaxLines:      2,
		}},
		woxwidget.Text{
			Value: s.tr("i18n:ui_wrapped_cover_hint"),
			Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace},
			Color: colorTextMuted,
		},
	)
	return woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Gap:                8,
		Children:           children,
	}
}

// ---------------------------------------------------------------------------
// 00 · Cover (Seamless Launcher Flight + Hourly Dial)
// ---------------------------------------------------------------------------
func (s *session) buildSlide00Cover(width, height float32, elapsed, dialElapsed time.Duration) woxwidget.Widget {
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

	// Compressed intro timeline (~3.1s total):
	// Phase 1: Launcher proxy search bar flight (0..480ms) & brief settle (480..620ms)
	// Phase 2: Mechanical split-flap flip into welcome message (620..1580ms)
	// Phase 3: Linger (1580..2220ms) & fade-out (2220..2560ms)
	// Phase 4: Cover editorial reveal (2420..3100ms)
	showHandoff := !s.handoffPlayed
	flightT := easeOutCubic(clamp01(float32(elapsed) / float32(480*time.Millisecond)))
	barVisible := showHandoff && elapsed < 2560*time.Millisecond
	revealStart := 2420
	coverFadeDur := 460
	opensDelay := 40
	opensDur := 620
	if !showHandoff {
		revealStart = 0
		coverFadeDur = 240
		opensDelay = 20
		opensDur = 460
	}

	var children []woxwidget.StackChild

	coverAlpha := staggerAlpha(elapsed, revealStart, coverFadeDur)
	if !s.skipSlideAnim {
		dialElapsed -= time.Duration(revealStart+coverFadeDur) * time.Millisecond
	}
	dialProgress := clamp01(float32(dialElapsed) / float32(coverDialDuration))
	dialSize := min(float32(340), min(width*0.36, height*0.64))

	topBar := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children: []woxwidget.Widget{
			woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Gap:                9,
				Children: []woxwidget.Widget{
					s.woxBrandIcon(20),
					woxwidget.Text{
						Value: "WOX · WRAPPED",
						Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace},
						Color: colorAmber,
					},
				},
			},
			woxwidget.Text{
				Value: fmt.Sprintf("%d", r.Year),
				Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace},
				Color: colorTextMuted,
			},
		},
	}

	if !r.Eligible {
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
							topBar,
							woxwidget.Flex{
								Axis:               woxwidget.Horizontal,
								MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
								CrossAxisAlignment: woxwidget.CrossAxisCenter,
								Children: []woxwidget.Widget{
									woxwidget.Flex{
										Axis: woxwidget.Vertical,
										Gap:  12,
										Children: []woxwidget.Widget{
											woxwidget.Text{Value: fmt.Sprintf("%d.", r.Year), Style: woxui.TextStyle{Size: 64, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
											woxwidget.Text{Value: s.tr("i18n:ui_wrapped_not_enough_data"), Style: woxui.TextStyle{Size: 18}, Color: colorTextMuted},
										},
									},
									s.coverDial(dialSize, dialProgress),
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
		var heroNum, headline, subline string
		leftMaxW := max(float32(280), width-dialSize-156)

		if r.IsShortTerm {
			heroNum = s.trFmt("i18n:ui_wrapped_cover_short_hero", "{days}", fmt.Sprintf("%d", r.ActiveDays))
			avgStr := formatAvgDaily(r.DailyAvgOpens)
			if r.HasEarlierHistory {
				headline = s.trFmt("i18n:ui_wrapped_cover_recorded_opens",
					"{days}", fmt.Sprintf("%d", r.ActiveDays),
					"{count}", formatComma(opensCount),
				)
				subline = s.trFmt("i18n:ui_wrapped_cover_recorded_fast", "{avg}", avgStr)
			} else {
				headline = s.trFmt("i18n:ui_wrapped_cover_short_opens", "{count}", formatComma(opensCount))
				subline = s.trFmt("i18n:ui_wrapped_cover_short_fast", "{avg}", avgStr)
			}
		} else {
			heroNum = formatComma(opensCount)
			headline = s.trFmt("i18n:ui_wrapped_cover_opens", "{count}", formatComma(r.TotalOpens))
			subline = s.tr("i18n:ui_wrapped_cover_sub")
		}

		heroSize := float32(76)
		if r.IsShortTerm {
			heroSize = 52
		}

		leftHero := woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  14,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					CrossAxisAlignment: woxwidget.CrossAxisEnd,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: heroNum, Style: woxui.TextStyle{Size: heroSize, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.Text{Value: ".", Style: woxui.TextStyle{Size: heroSize, Weight: woxui.FontWeightSemibold}, Color: colorAmber},
					},
				},
				woxwidget.Container{Width: min(float32(420), leftMaxW), Height: 1, Color: colorHairline},
				woxwidget.TextBlock{Value: headline, Width: leftMaxW, MinLineHeight: 30, MaxLines: 2, Style: woxui.TextStyle{Size: 21, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
				woxwidget.TextBlock{Value: subline, Width: leftMaxW, MinLineHeight: 22, MaxLines: 2, Style: woxui.TextStyle{Size: 15}, Color: colorTextMuted},
			},
		}

		children = append(children, woxwidget.StackChild{
			StretchWidth:  true,
			StretchHeight: true,
			Child: woxwidget.Opacity{
				Value: coverAlpha,
				Child: woxwidget.Container{
					Padding: woxwidget.Insets{Left: 56, Right: 56, Top: 40, Bottom: 34},
					Child: woxwidget.Flex{
						Axis:              woxwidget.Vertical,
						MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
						Children: []woxwidget.Widget{
							topBar,
							woxwidget.Flex{
								Axis:               woxwidget.Horizontal,
								MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
								CrossAxisAlignment: woxwidget.CrossAxisCenter,
								Children: []woxwidget.Widget{
									leftHero,
									s.coverDial(dialSize, dialProgress),
								},
							},
							s.coverFooter(),
						},
					},
				},
			},
		})
	}

	// Flying Launcher Search Bar Proxy Overlay (0..2560ms)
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
		if elapsed > 2220*time.Millisecond {
			outT := easeOutCubic(clamp01(float32(elapsed-2220*time.Millisecond) / float32(340*time.Millisecond)))
			barAlpha = 1 - outT
			liftY = -14 * outT
		}

		yearStr := fmt.Sprintf("%d", r.Year)
		fromText := strings.TrimSpace(s.deps.Origin.QueryText)
		if fromText == "" {
			fromText = yearStr
		}
		toText := s.trFmt("i18n:ui_wrapped_handoff_welcome", "{year}", yearStr)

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
								s.woxBrandIcon(26),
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
	if elapsed < 600*time.Millisecond {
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

	tileAlpha := uint8(255 * clamp01(float32(elapsed-600*time.Millisecond)/float32(120*time.Millisecond)))
	slotStep := 42 * time.Millisecond
	if n > 1 && time.Duration(n-1)*slotStep > 600*time.Millisecond {
		slotStep = 600 * time.Millisecond / time.Duration(n-1)
	}
	const slotDur = 320 * time.Millisecond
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

		slotStart := 620*time.Millisecond + time.Duration(i)*slotStep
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
// 01 · Days We Met (Spotlight Busiest Day + Heatmap)
// ---------------------------------------------------------------------------
func (s *session) buildSlide01Days(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	sweepProgress := clamp01(float32(elapsed) / float32(heatmapDuration))

	heatmapW := width - 88
	heatmapH := float32(138)

	var milestoneDate string
	if r.Milestone.Valid {
		milestoneDate = r.Milestone.Timestamp.Format("2006-01-02")
	}

	spotlightBusiest := r.BusiestDay.Count > 0 && (r.BusiestDay.Multiplier >= 1.5 || r.ActiveDays >= 3)
	var heroText, heroSub, heroPrompt string
	if spotlightBusiest {
		busiestCount := countUpInt64(r.BusiestDay.Count, elapsed, 40, 420)
		heroText = s.formatMonthDay(r.BusiestDay.Date) + "."
		heroSub = s.trFmt("i18n:ui_wrapped_busiest_hero_line", "{count}", formatComma(busiestCount))
		if r.BusiestDay.Multiplier >= 1.4 {
			heroSub = heroSub + " " + s.trFmt("i18n:ui_wrapped_busiest_hero_mult", "{mult}", fmt.Sprintf("%.1f", r.BusiestDay.Multiplier))
		}
		heroPrompt = s.tr("i18n:ui_wrapped_busiest_prompt")
	} else {
		daysCount := countUpInt64(int64(r.ActiveDays), elapsed, 40, 420)
		heroText = s.trFmt("i18n:ui_wrapped_days_headline", "{days}", fmt.Sprintf("%d", daysCount))
		heroSub = s.trFmt("i18n:ui_wrapped_days_sub",
			"{days}", fmt.Sprintf("%d", r.ActiveDays),
			"{streak}", fmt.Sprintf("%d", r.LongestStreak),
		)
	}

	callouts := make([]woxwidget.Widget, 0, 3)
	if spotlightBusiest {
		callouts = append(callouts, s.calloutBlock(
			s.tr("i18n:ui_wrapped_days_callout_title"),
			s.trFmt("i18n:ui_wrapped_days_summary_callout",
				"{days}", fmt.Sprintf("%d", r.ActiveDays),
				"{streak}", fmt.Sprintf("%d", r.LongestStreak),
			),
			true,
			staggerAlpha(elapsed, 620, 260),
		))
	} else if r.BusiestDay.Count > 0 {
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
			target = s.displayAppName(r.Milestone.AppName, 0)
		} else if target != "" {
			target = s.displayPluginName(target, 0)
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

	monthWidgets := make([]woxwidget.Widget, 0, 7)
	for _, m := range []int{1, 3, 5, 7, 9, 11, 12} {
		monthWidgets = append(monthWidgets, woxwidget.Text{
			Value: s.monthShort(m),
			Style: woxui.TextStyle{Size: 11, Family: woxui.FontFamilyMonospace},
			Color: colorTextMuted,
		})
	}

	headerKids := []woxwidget.Widget{
		woxwidget.Text{Value: s.tr("i18n:ui_wrapped_01_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
		woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			CrossAxisAlignment: woxwidget.CrossAxisEnd,
			Gap:                16,
			Children: []woxwidget.Widget{
				woxwidget.Text{Value: heroText, Style: woxui.TextStyle{Size: 44, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
				woxwidget.Container{
					Padding: woxwidget.Insets{Bottom: 8},
					Child:   woxwidget.Text{Value: heroSub, Style: woxui.TextStyle{Size: 15}, Color: colorTextMuted},
				},
			},
		},
	}
	if heroPrompt != "" {
		headerKids = append(headerKids, woxwidget.Text{
			Value: heroPrompt,
			Style: woxui.TextStyle{Size: 14},
			Color: colorAmber,
		})
	}

	return woxwidget.Container{
		Width:   width,
		Height:  height,
		Padding: woxwidget.Insets{Left: 44, Right: 44, Top: 32, Bottom: 26},
		Child: woxwidget.Flex{
			Axis:              woxwidget.Vertical,
			MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis:     woxwidget.Vertical,
					Gap:      8,
					Children: headerKids,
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
		parts = append(parts, s.displayAppName(d.TopAppName, 0))
	}
	if d.TopPluginName != "" {
		parts = append(parts, s.displayPluginName(d.TopPluginName, 0))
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
	peakSub := s.tr("i18n:ui_wrapped_clock_sub")
	if r.PeakHour >= 0 {
		peakStr = fmt.Sprintf("%02d:00–%02d:00", r.PeakHour, (r.PeakHour+1)%24)
		if appName := r.Hours[r.PeakHour].TopAppName; appName != "" {
			peakSub = s.trFmt("i18n:ui_wrapped_clock_peak_app", "{app}", s.displayAppName(appName, 0))
		}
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
			parts = append(parts, s.displayAppName(hb.TopAppName, 0))
		}
		if hb.TopPluginName != "" {
			parts = append(parts, s.displayPluginName(hb.TopPluginName, 0))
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
						woxwidget.Text{Value: peakStr, Style: woxui.TextStyle{Size: min(48, chartW/7), Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.TextBlock{Value: peakSub, Width: chartW, MinLineHeight: 20, MaxLines: 2, Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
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

	// Both times are medians of the first open on each active day.
	ww := r.WorkdayWeekend
	wdTime, weTime := "—", "—"
	if ww.HasComparison {
		wdTime = formatMinuteOfDay(ww.WorkdayFirstMinute)
		weTime = formatMinuteOfDay(ww.WeekendFirstMinute)
	}
	colW := rightW / 2
	sceneW := min(float32(184), colW-28, height*.34)
	progress := clamp01(float32(elapsed) / float32(morningDuration))
	morning := func(label, clock string, color woxui.Color, paint func(*woxui.DisplayList, woxui.Rect, float32)) woxwidget.Widget {
		return woxwidget.Align{
			Width: colW, Height: height * .53, Horizontal: .5, Vertical: .5,
			Child: woxwidget.Flex{
				Axis:               woxwidget.Vertical,
				MainAxisAlignment:  woxwidget.MainAxisCenter,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Gap:                10,
				Children: []woxwidget.Widget{
					woxwidget.Text{Value: label, Style: woxui.TextStyle{Size: 14, Weight: woxui.FontWeightSemibold}, Color: colorTextMuted},
					woxwidget.Text{Value: clock, Style: woxui.TextStyle{Size: min(36, colW/4), Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: color},
					woxwidget.PaintOverlay{
						Child: woxwidget.Container{Width: sceneW, Height: sceneW * .78},
						Paint: func(list *woxui.DisplayList, bounds woxui.Rect) { paint(list, bounds, progress) },
					},
				},
			},
		}
	}
	rightPane := woxwidget.Container{
		Width: rightW, Height: height,
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Children: []woxwidget.Widget{
				woxwidget.Align{Width: rightW, Height: height * .15, Horizontal: .5, Vertical: .5, Child: woxwidget.Text{
					Value: s.tr("i18n:ui_wrapped_clock_first"), Style: woxui.TextStyle{Size: 16, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary,
				}},
				woxwidget.Flex{Axis: woxwidget.Horizontal, Children: []woxwidget.Widget{
					woxwidget.Container{RightBorderWidth: 1, RightBorderColor: colorHairline, Child: morning(s.tr("i18n:ui_wrapped_workday"), wdTime, colorTextPrimary, paintCityMorning)},
					morning(s.tr("i18n:ui_wrapped_weekend"), weTime, colorAmber, paintWeekendMorning),
				}},
				woxwidget.Container{Width: rightW, Height: height * .32, TopBorderWidth: 1, TopBorderColor: colorHairline,
					Child: woxwidget.Align{Horizontal: .5, Vertical: .5, Child: woxwidget.TextBlock{
						Value: s.morningComparison(ww), Width: rightW - 56, Centered: true, MinLineHeight: 24, MaxLines: 4, Style: woxui.TextStyle{Size: 16}, Color: colorTextPrimary,
					}},
				},
			},
		},
	}

	return woxwidget.Flex{
		Axis:     woxwidget.Horizontal,
		Children: []woxwidget.Widget{leftPane, rightPane},
	}
}

// Avoid suggesting a change in routine for small differences or incomplete weeks.
func (s *session) morningComparison(ww wrapped.WorkdayWeekendReport) string {
	if !ww.HasComparison {
		return s.tr("i18n:ui_wrapped_clock_missing")
	}
	minutes := ww.DiffMinutes
	key := "i18n:ui_wrapped_clock_first_later"
	if minutes < 0 {
		minutes = -minutes
		key = "i18n:ui_wrapped_clock_first_earlier"
	}
	if minutes < 20 {
		return s.tr("i18n:ui_wrapped_clock_similar")
	}
	var parts []string
	if minutes >= 60 {
		parts = append(parts, s.trFmt("i18n:ui_wrapped_clock_hours", "{hours}", strconv.Itoa(minutes/60)))
	}
	if minutes%60 != 0 {
		parts = append(parts, s.trFmt("i18n:ui_wrapped_clock_minutes", "{mins}", strconv.Itoa(minutes%60)))
	}
	return s.trFmt(key, "{duration}", strings.Join(parts, " "))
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
			"{top}", s.displayAppName(r.TopApps[0].Name, 0),
			"{companion}", s.displayAppName(r.LongestCompanion.Name, 1),
			"{days}", fmt.Sprintf("%d", r.LongestCompanion.ActiveDays),
		)
	} else if len(r.TopApps) > 0 {
		companionText = s.trFmt("i18n:ui_wrapped_friends_top_sub",
			"{app}", s.displayAppName(r.TopApps[0].Name, 0),
			"{days}", fmt.Sprintf("%d", r.TopApps[0].ActiveDays),
		)
	}

	rows := make([]woxwidget.Widget, 0, len(r.TopApps))
	for i, app := range r.TopApps {
		name := s.displayAppName(app.Name, i)
		img := s.resolveIcon(app.Icon, "friends:"+app.ID, 96)
		dayCol := colorTextMuted
		if r.LongestCompanion != nil && app.ID == r.LongestCompanion.ID {
			dayCol = colorAmber
		}
		barColor := colorWithAlpha(colorTextPrimary, 140)
		if i == 0 {
			barColor = colorAmber
		}
		// Use the final leader count as the scale while its headline is still counting up.
		ratio := float32(app.Launches) / float32(max(int64(1), r.TopApps[0].Launches))
		progress := staggerAlpha(elapsed, 160+80*i, 600)
		rows = append(rows, woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  9,
			Children: []woxwidget.Widget{
				woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Gap:                12,
					Children: []woxwidget.Widget{
						s.iconBadge(img, firstRuneUpper(name), 30, i == 0),
						woxwidget.Expanded{Child: woxwidget.TextBlock{Value: name, MaxLines: 1, HardEllipsis: true, Style: woxui.TextStyle{Size: 15, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary}},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(app.Launches)), Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_days_short", "{days}", strconv.Itoa(app.ActiveDays)), Style: woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace}, Color: dayCol},
					},
				},
				woxwidget.PaintOverlay{
					Child: woxwidget.Container{Width: leftW - 72, Height: 4, Radius: 2, Color: colorTrackBg},
					Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
						bounds.Width *= ratio * progress
						if bounds.Width > 0 {
							list.FillRoundedRect(bounds, 2, barColor)
						}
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
			Axis: woxwidget.Vertical,
			Gap:  20,
			Children: []woxwidget.Widget{
				func() woxwidget.Widget {
					headerChildren := []woxwidget.Widget{
						woxwidget.Text{Value: s.tr("i18n:ui_wrapped_03_eyebrow"), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", formatComma(topLaunches)), Style: woxui.TextStyle{Size: 44, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
						woxwidget.TextBlock{Value: companionText, Width: leftW - 72, MinLineHeight: 20, MaxLines: 2, Style: woxui.TextStyle{Size: 14}, Color: colorTextMuted},
					}
					if len(r.TopApps) > 0 && !s.privacyMode {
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
				woxwidget.Expanded{Child: woxwidget.Align{
					Vertical: .5,
					Child:    woxwidget.Flex{Axis: woxwidget.Vertical, Gap: min(24, height*.036), Children: rows},
				}},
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

	primaryName := s.displayAppName(st.PrimaryApp.Name, 0)
	secondaryName := s.displayAppName(st.SecondaryApp.Name, 1)
	storyProgress := clamp01(float32(elapsed-140*time.Millisecond) / float32(900*time.Millisecond))

	switch st.Kind {
	case wrapped.AppStoryRankReversal:
		headline = s.trFmt("i18n:ui_wrapped_story_reversal_head",
			"{month}", fmt.Sprintf("%d", st.FirstSeen.Month()),
			"{day}", fmt.Sprintf("%d", st.FirstSeen.Day()),
			"{primary}", primaryName,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_reversal_sub",
			"{month}", s.monthName(st.OvertakeMonth),
			"{secondary}", secondaryName,
		)
		pImg := s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 20)
		sImg := s.resolveIcon(st.SecondaryApp.Icon, "app:"+st.SecondaryApp.ID, 20)
		if s.privacyMode {
			pImg, sImg = nil, nil
		}
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: width - 64, Height: 175},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintCrossoverChart(list, bounds, st, pImg, sImg, storyProgress)
			},
		}
	case wrapped.AppStoryInseparablePair:
		pairCount := countUpInt64(st.PairCount, elapsed, 140, 720)
		headline = s.trFmt("i18n:ui_wrapped_story_pair_head",
			"{primary}", primaryName,
			"{count}", fmt.Sprintf("%d", pairCount),
			"{secondary}", secondaryName,
		)
		subline = s.tr("i18n:ui_wrapped_pair_punch")
		pImg := s.resolveIcon(st.PrimaryApp.Icon, "app:"+st.PrimaryApp.ID, 32)
		sImg := s.resolveIcon(st.SecondaryApp.Icon, "app:"+st.SecondaryApp.ID, 32)
		visual = woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Gap:  10,
			Children: []woxwidget.Widget{
				woxwidget.PaintOverlay{
					Child: woxwidget.Container{Width: width - 64, Height: 64},
					Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
						paintInseparablePair(list, bounds, pImg, sImg, firstRuneUpper(primaryName), firstRuneUpper(secondaryName), s.privacyMode, storyProgress)
					},
				},
				woxwidget.Flex{
					Axis:              woxwidget.Horizontal,
					MainAxisAlignment: woxwidget.MainAxisSpaceBetween,
					Children: []woxwidget.Widget{
						woxwidget.Text{Value: primaryName, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
						woxwidget.Text{Value: s.trFmt("i18n:ui_wrapped_count_times", "{count}", fmt.Sprintf("%d", pairCount)), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
						woxwidget.Text{Value: secondaryName, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
					},
				},
			},
		}
	case wrapped.AppStoryWeekendOnly:
		headline = s.trFmt("i18n:ui_wrapped_story_weekend_head",
			"{count}", fmt.Sprintf("%d", st.TotalCount),
			"{primary}", primaryName,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_weekend_sub", "{count}", fmt.Sprintf("%d", st.WeekendCount))
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: width - 64, Height: 56},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintWeekendSplitBar(list, bounds, st.TotalCount, st.WeekendCount, storyProgress)
			},
		}
	case wrapped.AppStoryBriefInfatuation:
		headline = s.trFmt("i18n:ui_wrapped_story_spike_head",
			"{month}", fmt.Sprintf("%d", st.SpikeMonth),
			"{count}", fmt.Sprintf("%d", st.SpikeCount),
			"{primary}", primaryName,
		)
		subline = s.trFmt("i18n:ui_wrapped_story_spike_sub", "{count}", fmt.Sprintf("%d", st.AfterCount))
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: width - 64, Height: 92},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintMonthlySparkBars(list, bounds, st.SpikeCount, st.AfterCount, storyProgress)
			},
		}
	case wrapped.AppStoryAllYearCompanion:
		headline = s.trFmt("i18n:ui_wrapped_story_allyear_head", "{apps}", fmt.Sprintf("%d", s.deps.Report.DistinctApps))
		subline = s.trFmt("i18n:ui_wrapped_story_allyear_sub", "{primary}", primaryName)
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: width - 64, Height: 34},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintAllYearChain(list, bounds, storyProgress)
			},
		}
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
	showGrid := visual == nil && !s.privacyMode && len(s.deps.Report.WallApps) > 0
	if showGrid {
		children = append(children, woxwidget.Expanded{Child: woxwidget.Align{
			Horizontal: .5, Vertical: .5,
			Child: s.appGrid(width-64, elapsed),
		}})
	} else if visual != nil {
		children = append(children, visual, woxwidget.Container{Height: 1})
	}

	topCategory := wrapped.AppCategoryUnknown
	if len(s.deps.Report.TopApps) > 0 && !s.privacyMode {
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
	if !showGrid && st.Kind != wrapped.AppStoryRankReversal && st.Kind != wrapped.AppStoryInseparablePair && !s.privacyMode {
		illuSize := min(float32(180), min(width*0.44, height*0.38))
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
// 04 · Tools You Rely On (Concrete Actions Ledger)
// ---------------------------------------------------------------------------
func (s *session) concretePluginActionLine(p wrapped.PluginSummary, idx int, count int64) string {
	cntStr := formatComma(count)
	name := s.displayPluginName(p.Name, idx)
	if s.privacyMode {
		return s.trFmt("i18n:ui_wrapped_tools_action_generic", "{plugin}", name, "{count}", cntStr)
	}
	switch p.ID {
	case common.ClipboardPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_clipboard", "{count}", cntStr)
	case common.FileSearchPluginID, common.FolderPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_files", "{count}", cntStr)
	case common.CalculatorPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_calculator", "{count}", cntStr)
	case common.WebSearchPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_websearch", "{count}", cntStr)
	case common.URLPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_url", "{count}", cntStr)
	case common.ConverterPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_converter", "{count}", cntStr)
	case common.EmojiPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_emoji", "{count}", cntStr)
	case common.ShellPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_shell", "{count}", cntStr)
	case common.BrowserBookmarkPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_bookmark", "{count}", cntStr)
	case common.NotesPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_notes", "{count}", cntStr)
	case common.SnippetsPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_snippets", "{count}", cntStr)
	case common.AIChatPluginID, common.AICommandPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_ai", "{count}", cntStr)
	case common.ScreenshotPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_screenshot", "{count}", cntStr)
	case common.WindowManagerPluginID:
		return s.trFmt("i18n:ui_wrapped_tools_action_window", "{count}", cntStr)
	default:
		return s.trFmt("i18n:ui_wrapped_tools_action_generic", "{plugin}", name, "{count}", cntStr)
	}
}

func (s *session) buildSlide04Tools(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	leftW := width * 0.54
	rightW := width - leftW

	var maxPlug int64 = 1
	if len(r.TopPlugins) > 0 && r.TopPlugins[0].Count > 0 {
		maxPlug = r.TopPlugins[0].Count
	}

	rows := make([]woxwidget.Widget, 0, len(r.TopPlugins))
	for i, p := range r.TopPlugins {
		img := s.resolveIcon(p.Icon, "plugin:"+p.ID, 20)
		name := s.displayPluginName(p.Name, i)
		initial := firstRuneUpper(name)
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
								woxwidget.Text{Value: name, Style: woxui.TextStyle{Size: 14}, Color: colorTextPrimary},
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
						woxwidget.TextBlock{Value: s.tr("i18n:ui_wrapped_tools_title"), Width: leftW - 72, MinLineHeight: 30, MaxLines: 2, Style: woxui.TextStyle{Size: 21, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
					},
				},
				woxwidget.Flex{Axis: woxwidget.Vertical, Gap: 14, Children: rows},
				woxwidget.Container{Height: 1},
			},
		},
	}

	ledgerLimit := min(3, len(r.TopPlugins))
	ledgerLines := make([]woxwidget.Widget, 0, ledgerLimit+2)
	for i := 0; i < ledgerLimit; i++ {
		cnt := countUpInt64(r.TopPlugins[i].Count, elapsed, 100+i*110, 480)
		ledgerLines = append(ledgerLines, woxwidget.Opacity{
			Value: staggerAlpha(elapsed, 80+i*110, 260),
			Child: woxwidget.TextBlock{
				Value:         s.concretePluginActionLine(r.TopPlugins[i], i, cnt),
				Width:         rightW - 96,
				MinLineHeight: 28,
				MaxLines:      2,
				Style:         woxui.TextStyle{Size: 18, Weight: woxui.FontWeightSemibold},
				Color:         colorTextPrimary,
			},
		})
	}
	if ledgerLimit > 0 {
		ledgerLines = append(ledgerLines, woxwidget.Opacity{
			Value: staggerAlpha(elapsed, 460, 300),
			Child: woxwidget.TextBlock{
				Value:         s.tr("i18n:ui_wrapped_tools_habit_punch"),
				Width:         rightW - 96,
				MinLineHeight: 22,
				MaxLines:      2,
				Style:         woxui.TextStyle{Size: 14},
				Color:         colorAmber,
			},
		})
	}

	ts := r.ToolStory
	var storyNote string
	switch ts.Kind {
	case wrapped.ToolStoryGrowingHabit:
		earlyM := ts.EarlyMonth
		lateM := ts.LateMonth
		if earlyM < 1 || earlyM > 12 {
			earlyM = 1
		}
		if lateM < 1 || lateM > 12 {
			lateM = 12
		}
		storyNote = s.trFmt("i18n:ui_wrapped_tool_growing_body",
			"{early}", fmt.Sprintf("%d", ts.EarlyCount),
			"{earlyMonth}", s.monthName(earlyM),
			"{late}", fmt.Sprintf("%d", ts.LateCount),
			"{lateMonth}", s.monthName(lateM),
		)
	case wrapped.ToolStoryPluginExploration:
		storyNote = s.trFmt("i18n:ui_wrapped_tool_explore_head", "{tried}", fmt.Sprintf("%d", ts.TriedCount)) + " " +
			s.trFmt("i18n:ui_wrapped_tool_explore_body", "{retained}", fmt.Sprintf("%d", ts.RetainedCount))
	case wrapped.ToolStoryFrequentDays:
		storyNote = s.trFmt("i18n:ui_wrapped_tool_days_head",
			"{days}", fmt.Sprintf("%d", ts.ActiveDays),
			"{plugin}", s.displayPluginName(ts.PluginName, 0),
		)
	default:
		if ledgerLimit == 0 {
			ledgerLines = append(ledgerLines,
				woxwidget.TextBlock{Value: s.tr("i18n:ui_wrapped_tools_empty_title"), Width: rightW - 96, MinLineHeight: 28, MaxLines: 2, Style: woxui.TextStyle{Size: 20, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary},
				woxwidget.TextBlock{Value: s.tr("i18n:ui_wrapped_tools_empty_body"), Width: rightW - 96, MinLineHeight: 22, MaxLines: 2, Style: woxui.TextStyle{Size: 15}, Color: colorTextMuted},
			)
		}
	}
	if storyNote != "" {
		ledgerLines = append(ledgerLines, woxwidget.Container{
			TopBorderWidth: 1,
			TopBorderColor: colorHairline,
			Padding:        woxwidget.Insets{Top: 12},
			Child: woxwidget.TextBlock{
				Value:         storyNote,
				Width:         rightW - 96,
				MinLineHeight: 20,
				MaxLines:      2,
				Style:         woxui.TextStyle{Size: 13, Family: woxui.FontFamilyMonospace},
				Color:         colorTextMuted,
			},
		})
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
					Axis:     woxwidget.Vertical,
					Gap:      12,
					Children: ledgerLines,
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
// 05 · Dynamic Year Shift (Every story gets its own animation)
// ---------------------------------------------------------------------------
func (s *session) buildSlide05Shift(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	st := r.ShiftStory
	visProgress := clamp01(float32(elapsed-80*time.Millisecond) / float32(820*time.Millisecond))
	var title, lead, punch string
	var visual woxwidget.Widget

	switch st.Kind {
	case wrapped.ShiftStoryLauncherToToolbox:
		earlyM, lateM := st.EarlyMonth, st.LateMonth
		if earlyM < 1 || earlyM > 12 {
			earlyM = 1
		}
		if lateM < 1 || lateM > 12 {
			lateM = 12
		}
		title = s.tr("i18n:ui_wrapped_shift_title_changed")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_changed",
			"{earlyMonth}", s.monthName(earlyM),
			"{lateMonth}", s.monthName(lateM),
			"{early}", fmt.Sprintf("%d", st.EarlyAppRatio),
			"{late}", fmt.Sprintf("%d", st.LateAppRatio),
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_familiar")
		visual = s.buildShiftDotCompare(s.monthShort(earlyM), s.monthShort(lateM), st.EarlyAppRatio, st.LateAppRatio, elapsed)
	case wrapped.ShiftStoryFocusedLauncher:
		title = s.tr("i18n:ui_wrapped_shift_title_unchanged")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_focused", "{pct}", fmt.Sprintf("%d", st.FocusedPercent))
		punch = s.tr("i18n:ui_wrapped_shift_punch_focused")
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: min(float32(360), width-112), Height: 30},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintShiftFocusedBar(list, bounds, st.FocusedPercent, visProgress)
			},
		}
	case wrapped.ShiftStoryGrowingFrequency:
		earlyM, lateM := st.EarlyMonth, st.LateMonth
		if earlyM < 1 || earlyM > 12 {
			earlyM = 1
		}
		if lateM < 1 || lateM > 12 {
			lateM = 12
		}
		title = s.tr("i18n:ui_wrapped_shift_title_more")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_more",
			"{earlyMonth}", s.monthName(earlyM),
			"{lateMonth}", s.monthName(lateM),
			"{early}", fmt.Sprintf("%.0f", st.EarlyDailyAvg),
			"{late}", fmt.Sprintf("%.0f", st.LateDailyAvg),
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_more")
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: 260, Height: 96},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintShiftFrequencyBars(list, bounds, st.EarlyDailyAvg, st.LateDailyAvg, visProgress)
			},
		}
	case wrapped.ShiftStoryReturner:
		title = s.tr("i18n:ui_wrapped_shift_title_return")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_return",
			"{gap}", fmt.Sprintf("%d", st.GapDays),
			"{date}", st.ReturnDate,
		)
		punch = s.tr("i18n:ui_wrapped_shift_punch_return")
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: min(float32(460), width-112), Height: 48},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintShiftReturnerTimeline(list, bounds, visProgress)
			},
		}
	case wrapped.ShiftStoryNewcomer:
		if r.HasEarlierHistory {
			title = s.tr("i18n:ui_wrapped_shift_title_recorded")
			lead = s.trFmt("i18n:ui_wrapped_shift_lead_recorded",
				"{date}", st.FirstDate,
				"{count}", formatComma(st.TotalOpens),
			)
			punch = s.tr("i18n:ui_wrapped_shift_punch_recorded")
		} else {
			title = s.tr("i18n:ui_wrapped_shift_title_new")
			lead = s.trFmt("i18n:ui_wrapped_shift_lead_new",
				"{date}", st.FirstDate,
				"{count}", formatComma(st.TotalOpens),
			)
			punch = s.tr("i18n:ui_wrapped_shift_punch_new")
		}
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: min(float32(440), width-112), Height: 40},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintShiftNewcomerDots(list, bounds, st.TotalOpens, visProgress)
			},
		}
	default:
		title = s.tr("i18n:ui_wrapped_shift_title_steady")
		lead = s.trFmt("i18n:ui_wrapped_shift_lead_steady", "{count}", formatComma(st.TotalOpens))
		punch = s.tr("i18n:ui_wrapped_shift_punch_steady")
		visual = woxwidget.PaintOverlay{
			Child: woxwidget.Container{Width: min(float32(480), width-112), Height: 64},
			Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
				paintShiftSteadyWave(list, bounds, r.Weeks, visProgress)
			},
		}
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

func (s *session) buildShiftDotCompare(earlyLabel, lateLabel string, earlyRatio, lateRatio int, elapsed time.Duration) woxwidget.Widget {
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
			makeRow(earlyLabel, earlyRatio, false),
			makeRow(lateLabel, lateRatio, true),
		},
	}
}

// ---------------------------------------------------------------------------
// 06 · Postcard
// ---------------------------------------------------------------------------
var postcardNow = time.Now

func (s *session) postcardSignoff(now time.Time, year int) (headerRight, line1, line2, line3 string) {
	nextYearStart := time.Date(year+1, time.January, 1, 0, 0, 0, 0, now.Location())
	remaining := nextYearStart.Sub(now)
	nextYearStr := fmt.Sprintf("%d", year+1)
	if remaining <= 0 {
		return s.trFmt("i18n:ui_wrapped_header_welcome", "{nextYear}", nextYearStr),
			s.trFmt("i18n:ui_wrapped_signoff_1_past", "{year}", fmt.Sprintf("%d", year)),
			s.trFmt("i18n:ui_wrapped_signoff_2_past", "{nextYear}", nextYearStr),
			s.tr("i18n:ui_wrapped_signoff_3_past")
	}
	headerRight = s.trFmt("i18n:ui_wrapped_header_see_you", "{nextYear}", nextYearStr)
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

func (s *session) buildNoteInput(fieldW float32) woxwidget.Widget {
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
}

func (s *session) buildSlide06Postcard(width, height float32, elapsed time.Duration) woxwidget.Widget {
	r := s.deps.Report
	opens := countUpInt64(r.TotalOpens, elapsed, 40, 460)
	opensProgress := clamp01(float32(elapsed-160*time.Millisecond) / float32(620*time.Millisecond))

	highlightText := s.postcardHighlight()

	// Comedic timing on the final line
	punchAlpha := staggerAlpha(elapsed, 1180, 320)

	// The note is addressed to next year's reader and never belongs in a shared image.
	var bottomBand woxwidget.Widget
	if s.exporting {
		bottomBand = woxwidget.Container{Width: width, Height: 1}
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
							s.buildNoteInput(min(float32(440), width-280)),
						},
					},
					woxwidget.Text{Value: fmt.Sprintf("%d.12 · WOX", r.Year), Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
				},
			},
		}
	}

	var highlightRow woxwidget.Widget = woxwidget.Container{Height: 1}
	if highlightText != "" {
		highlightRow = woxwidget.TextBlock{Value: highlightText, MinLineHeight: 24, MaxLines: 2, Style: woxui.TextStyle{Size: 16, Weight: woxui.FontWeightSemibold}, Color: colorTextPrimary}
	}

	headerRight, signoff1, signoff2, signoff3 := s.postcardSignoff(postcardNow(), r.Year)
	wallIcons := s.collectPostcardWallIcons()
	wallProgress := clamp01(float32(elapsed) / float32(900*time.Millisecond))

	// Let the chart, wrapped highlight and note reserve their actual heights before
	// allocating the remaining space to the sign-off and icon wall.
	return woxwidget.Container{Width: width, Height: height, Child: woxwidget.Flex{
		Axis: woxwidget.Vertical,
		Children: []woxwidget.Widget{
			woxwidget.Container{
				Width:   width,
				Padding: woxwidget.Insets{Left: 44, Right: 44, Top: 28, Bottom: 12},
				Child: woxwidget.Flex{
					Axis: woxwidget.Vertical,
					Gap:  18,
					Children: []woxwidget.Widget{
						woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
							CrossAxisAlignment: woxwidget.CrossAxisCenter,
							Children: []woxwidget.Widget{
								woxwidget.Flex{
									Axis:               woxwidget.Horizontal,
									CrossAxisAlignment: woxwidget.CrossAxisCenter,
									Gap:                8,
									Children: []woxwidget.Widget{
										s.woxBrandIcon(18),
										woxwidget.Text{Value: fmt.Sprintf("WOX · %d", r.Year), Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorAmber},
									},
								},
								woxwidget.Text{Value: headerRight, Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace}, Color: colorTextMuted},
							},
						},
						woxwidget.Flex{
							Axis:               woxwidget.Horizontal,
							CrossAxisAlignment: woxwidget.CrossAxisEnd,
							Gap:                12,
							Children: []woxwidget.Widget{
								woxwidget.Text{Value: formatComma(opens), Style: woxui.TextStyle{Size: 56, Weight: woxui.FontWeightSemibold, Family: woxui.FontFamilyMonospace}, Color: colorTextPrimary},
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
						s.postcardOpensChart(width-88, opensProgress),
						woxwidget.Keyed{Key: "wrapped-postcard-highlight", Child: highlightRow},
					},
				},
			},
			woxwidget.Expanded{Child: woxwidget.Container{
				Padding: woxwidget.Insets{Left: 44, Right: 16, Bottom: 8},
				Child: woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					CrossAxisAlignment: woxwidget.CrossAxisStretch,
					Gap:                12,
					Children: []woxwidget.Widget{
						woxwidget.Expanded{Child: woxwidget.Container{
							Padding: woxwidget.Insets{Top: 6},
							Child: woxwidget.Flex{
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
						}},
						woxwidget.Expanded{Child: woxwidget.Keyed{Key: "wrapped-postcard-wall", Child: woxwidget.PaintOverlay{
							Paint: func(list *woxui.DisplayList, bounds woxui.Rect) {
								paintPostcardIconWall(list, bounds, wallIcons, s.privacyMode, wallProgress)
							},
						}}},
					},
				},
			}},
			woxwidget.Keyed{Key: "wrapped-postcard-note", Child: bottomBand},
		},
	}}
}

func (s *session) postcardHighlight() string {
	hl := s.deps.Report.Highlights
	if len(hl) == 0 {
		return ""
	}
	item := hl[0]
	primary := item.PrimaryName
	secondary := item.SecondaryName
	if s.privacyMode && item.Kind != wrapped.HighlightBusiestDay && item.Kind != wrapped.HighlightWorkdayWeekend {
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
			"{date}", s.formatMonthDay(item.PrimaryName),
			"{count}", fmt.Sprintf("%d", item.CountA),
		)
	default:
		return ""
	}
}

package edition2026

import (
	"fmt"
	"strings"
	"time"
	"wox/common"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	wrappedui "wox/ui/wrapped"
	"wox/wrapped"
)

type chapterID uint8

const (
	chapterCover chapterID = iota
	chapterDays
	chapterClock
	chapterFriends
	chapterTools
	chapterShift
	chapterPostcard
)

const (
	heatmapDuration    = 2300 * time.Millisecond
	morningDuration    = 3200 * time.Millisecond
	coverDialDuration  = 2200 * time.Millisecond
	coverIntroDuration = 3100 * time.Millisecond
	settledElapsed     = 10 * time.Second
)

func computeChapters(r wrapped.YearReport) []chapterID {
	if !r.Eligible {
		return []chapterID{chapterCover}
	}
	ch := []chapterID{chapterCover}
	if r.ActiveDays >= 3 {
		ch = append(ch, chapterDays)
	}
	if r.TotalOpens >= 10 {
		ch = append(ch, chapterClock)
	}
	if len(r.TopApps) > 0 {
		ch = append(ch, chapterFriends)
	}
	if len(r.TopPlugins) > 0 {
		ch = append(ch, chapterTools)
	}
	if r.ActiveDays >= 15 || r.QuietGap.Returned {
		ch = append(ch, chapterShift)
	}
	ch = append(ch, chapterPostcard)
	return ch
}

type session struct {
	deps     wrappedui.SessionDeps
	chapters []chapterID

	slide          int
	slideDirection int // 1 forward, -1 backward
	navGeneration  int
	privacyMode    bool
	exporting      bool

	capsuleDismissed bool
	handoffPlayed    bool
	coverIntroDone   bool
	skipSlideAnim    bool
	copied           bool
	copying          bool
	disposed         bool
	copyResetTimer   *time.Timer

	hoveredDayIdx     int
	hoveredHour       int
	hoveredOpenBar    int
	hoveredChapterIdx int
	hoverText         string

	noteController *woxwidget.TextEditingController
	noteFocus      *woxwidget.FocusNode
	lastSavedNote  string
	saveTimer      *time.Timer

	iconCache map[string]*woxui.Image
}

func newSession(deps wrappedui.SessionDeps) *session {
	s := &session{
		deps:              deps,
		chapters:          computeChapters(deps.Report),
		slideDirection:    1,
		hoveredDayIdx:     -1,
		hoveredHour:       -1,
		hoveredOpenBar:    -1,
		hoveredChapterIdx: -1,
		capsuleDismissed:  strings.TrimSpace(deps.Report.PreviousYearNote) == "",
		handoffPlayed:     deps.ReducedMotion,
		coverIntroDone:    deps.ReducedMotion,
		noteController:    woxwidget.NewTextEditingController(deps.Report.SavedNote),
		noteFocus:         &woxwidget.FocusNode{},
		lastSavedNote:     deps.Report.SavedNote,
		iconCache:         make(map[string]*woxui.Image),
	}
	return s
}

func (s *session) currentChapter() chapterID {
	if s.slide < 0 || s.slide >= len(s.chapters) {
		return chapterCover
	}
	return s.chapters[s.slide]
}

func (s *session) chapterTitle(ch chapterID) string {
	switch ch {
	case chapterCover:
		return s.tr("i18n:ui_wrapped_ch_00")
	case chapterDays:
		return s.tr("i18n:ui_wrapped_ch_01")
	case chapterClock:
		return s.tr("i18n:ui_wrapped_ch_02")
	case chapterFriends:
		return s.tr("i18n:ui_wrapped_ch_03")
	case chapterTools:
		return s.tr("i18n:ui_wrapped_ch_04")
	case chapterShift:
		return s.tr("i18n:ui_wrapped_ch_05")
	case chapterPostcard:
		return s.tr("i18n:ui_wrapped_ch_06")
	default:
		return ""
	}
}

// ExportCropRect returns the logical rectangle exported by Copy/Save PNG.
func (s *session) ExportCropRect(width, height float32) woxui.Rect {
	contentH := max(float32(200), height-wrappedui.FooterHeight)
	return woxui.Rect{X: 0, Y: 0, Width: width, Height: contentH}
}

func (s *session) Dispose() {
	s.disposed = true
	if s.saveTimer != nil {
		s.saveTimer.Stop()
		s.saveTimer = nil
	}
	if s.copyResetTimer != nil {
		s.copyResetTimer.Stop()
		s.copyResetTimer = nil
	}
	s.flushNote()
}

func (s *session) flushNote() {
	if s.deps.SaveNote == nil || s.noteController == nil {
		return
	}
	cur := strings.TrimSpace(s.noteController.Text())
	if cur != s.lastSavedNote {
		s.lastSavedNote = cur
		s.deps.SaveNote(s.deps.Report.Year, cur)
	}
}

func (s *session) scheduleNoteSave() {
	if s.deps.SaveNote == nil {
		return
	}
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	s.saveTimer = time.AfterFunc(450*time.Millisecond, func() {
		s.flushNote()
	})
}

func (s *session) OnTextInput(_ woxui.TextInputEvent) {
	s.scheduleNoteSave()
}

func (s *session) HandleKey(event woxui.KeyEvent) bool {
	if !event.Down {
		return false
	}
	if s.noteFocus != nil && s.noteFocus.HasFocus() {
		if event.Key == woxui.KeyEscape {
			s.noteFocus.Unfocus()
			s.flushNote()
			s.invalidate()
			return true
		}
		return false
	}

	if !s.capsuleDismissed && s.currentChapter() == chapterCover {
		if event.Key == woxui.KeyEnter || event.Key == woxui.KeyArrowRight {
			s.capsuleDismissed = true
			s.navGeneration++
			s.invalidate()
			return true
		}
	}

	// Reveal the full cover immediately when pressing Enter/Right during the intro flight.
	if s.currentChapter() == chapterCover && !s.handoffPlayed && !s.coverIntroDone && s.capsuleDismissed {
		if event.Key == woxui.KeyEnter || event.Key == woxui.KeyArrowRight {
			s.handoffPlayed = true
			s.coverIntroDone = true
			s.skipSlideAnim = true
			s.navGeneration++
			s.invalidate()
			return true
		}
	}

	switch event.Key {
	case woxui.KeyArrowRight, woxui.KeyEnter:
		if s.slide < len(s.chapters)-1 {
			s.goTo(s.slide + 1)
			return true
		}
		if event.Key == woxui.KeyEnter {
			s.flushNote()
			if s.deps.CloseWindow != nil {
				s.deps.CloseWindow()
			}
			return true
		}
	case woxui.KeyArrowLeft:
		if s.slide > 0 {
			s.goTo(s.slide - 1)
			return true
		}
	}
	return false
}

func (s *session) goTo(target int) {
	if target < 0 || target >= len(s.chapters) || target == s.slide {
		return
	}
	s.flushNote()
	if target > s.slide {
		s.slideDirection = 1
	} else {
		s.slideDirection = -1
	}
	if s.currentChapter() == chapterCover || s.chapters[target] != chapterCover {
		// Only play the Launcher-to-Wrapped handoff once on initial open.
		s.handoffPlayed = true
		s.coverIntroDone = true
	}
	s.skipSlideAnim = s.deps.ReducedMotion
	s.slide = target
	s.navGeneration++
	s.hoveredDayIdx = -1
	s.hoveredHour = -1
	s.hoveredOpenBar = -1
	s.hoverText = ""
	s.invalidate()
}

func (s *session) invalidate() {
	if s.deps.Invalidate != nil {
		s.deps.Invalidate()
	}
}

func (s *session) tr(key string) string {
	if s.deps.Translate != nil {
		return s.deps.Translate(key)
	}
	return key
}

func (s *session) nativeWindow() *woxui.Window {
	if s.deps.Window != nil {
		return s.deps.Window()
	}
	return nil
}

func (s *session) resolveIcon(img common.WoxImage, cacheKey string, size int) *woxui.Image {
	if s.deps.ResolveImage == nil || img.ImageType == "" {
		return nil
	}
	if cached, ok := s.iconCache[cacheKey]; ok {
		return cached
	}
	resolved := s.deps.ResolveImage(img, size)
	if resolved != nil {
		s.iconCache[cacheKey] = resolved
	}
	return resolved
}

func (s *session) displayAppName(name string, index int) string {
	if !s.privacyMode {
		return name
	}
	return fmt.Sprintf("%s #%d", s.tr("i18n:ui_wrapped_masked_app"), index+1)
}

func (s *session) displayPluginName(name string, index int) string {
	if !s.privacyMode {
		return name
	}
	return fmt.Sprintf("%s #%d", s.tr("i18n:ui_wrapped_masked_plugin"), index+1)
}

func (s *session) triggerExport(save bool) {
	if s.copying {
		return
	}
	s.copying = true
	s.exporting = true
	s.flushNote()
	s.invalidate()
	time.AfterFunc(45*time.Millisecond, func() {
		_ = woxui.Post(func() {
			if s.disposed {
				return
			}
			ok := false
			if save {
				if s.deps.SaveImage != nil {
					s.deps.SaveImage()
				}
			} else if s.deps.CopyImage != nil {
				ok = s.deps.CopyImage()
			}
			s.exporting = false
			s.copying = false
			if ok {
				s.copied = true
				if s.copyResetTimer != nil {
					s.copyResetTimer.Stop()
				}
				s.copyResetTimer = time.AfterFunc(1800*time.Millisecond, func() {
					_ = woxui.Post(func() {
						if s.disposed {
							return
						}
						s.copied = false
						s.invalidate()
					})
				})
			}
			s.invalidate()
		})
	})
}

func (s *session) Build(width, height float32) woxwidget.Widget {
	contentH := max(float32(200), height-wrappedui.FooterHeight)
	ch := s.currentChapter()
	playbackID := fmt.Sprintf("slide-%d-%d-%v", ch, s.navGeneration, s.capsuleDismissed)

	duration := 1150 * time.Millisecond
	if ch == chapterCover {
		if s.handoffPlayed {
			duration = coverDialDuration + 240*time.Millisecond
		} else {
			duration = coverIntroDuration + coverDialDuration
		}
	} else if ch == chapterDays {
		duration = heatmapDuration
	} else if ch == chapterClock {
		duration = morningDuration
	} else if ch == chapterPostcard {
		duration = 1650 * time.Millisecond
	}

	initElapsed := time.Duration(0)
	// Skipping the launcher flight reveals the final text immediately, but the dial
	// can still sweep without blocking navigation.
	if ch == chapterCover && s.skipSlideAnim && !s.deps.ReducedMotion {
		duration = coverDialDuration
	} else if s.deps.ReducedMotion || s.skipSlideAnim {
		duration = 0
		initElapsed = settledElapsed
	}

	body := woxwidget.TimelineAnimation{
		Key:        woxwidget.Key("wrapped-2026-timeline"),
		PlaybackID: playbackID,
		Duration:   duration,
		Elapsed:    initElapsed,
		Paused:     duration == 0,
		Builder: func(elapsed time.Duration) woxwidget.Widget {
			if ch == chapterCover && !s.coverIntroDone && elapsed >= coverIntroDuration {
				s.coverIntroDone = true
			}
			effectiveElapsed := elapsed
			if s.deps.ReducedMotion || s.skipSlideAnim {
				effectiveElapsed = settledElapsed
			}
			var slideWidget woxwidget.Widget
			switch ch {
			case chapterCover:
				slideWidget = s.buildSlide00Cover(width, contentH, effectiveElapsed, elapsed)
			case chapterDays:
				slideWidget = s.buildSlide01Days(width, contentH, effectiveElapsed)
			case chapterClock:
				slideWidget = s.buildSlide02Clock(width, contentH, effectiveElapsed)
			case chapterFriends:
				slideWidget = s.buildSlide03Friends(width, contentH, effectiveElapsed)
			case chapterTools:
				slideWidget = s.buildSlide04Tools(width, contentH, effectiveElapsed)
			case chapterShift:
				slideWidget = s.buildSlide05Shift(width, contentH, effectiveElapsed)
			default:
				slideWidget = s.buildSlide06Postcard(width, contentH, effectiveElapsed)
			}

			// Slide entry transition (280ms horizontal sheet glide + fade)
			enterT := easeOutCubic(clamp01(float32(effectiveElapsed) / float32(280*time.Millisecond)))
			shiftX := (1 - enterT) * 20 * float32(s.slideDirection)
			if s.deps.ReducedMotion || s.skipSlideAnim || (ch == chapterCover && !s.handoffPlayed && s.deps.Handoff.Active && s.capsuleDismissed) {
				shiftX = 0
				enterT = 1
			}

			return woxwidget.Opacity{
				Value: enterT,
				Child: woxwidget.Transform{
					Matrix: woxui.TranslationTransform(shiftX, 0),
					Child:  slideWidget,
				},
			}
		},
	}

	footer := s.buildFooter(width)

	return woxwidget.Container{
		Width:  width,
		Height: height,
		Color:  colorCanvas,
		Child: woxwidget.Flex{
			Axis: woxwidget.Vertical,
			Children: []woxwidget.Widget{
				woxwidget.Container{
					Width:  width,
					Height: contentH,
					Child:  body,
				},
				woxwidget.Container{
					Width:          width,
					Height:         wrappedui.FooterHeight,
					Color:          colorCanvas,
					TopBorderWidth: 1,
					TopBorderColor: colorHairline,
					Child:          footer,
				},
			},
		},
	}
}

func (s *session) buildFooter(width float32) woxwidget.Widget {
	total := len(s.chapters)
	rulerSegs := make([]woxwidget.Widget, 0, total)
	for i, ch := range s.chapters {
		idx := i
		title := s.chapterTitle(ch)
		segColor := colorWithAlpha(colorTextPrimary, 38)
		if i == s.slide {
			segColor = colorAmber
		} else if i == s.hoveredChapterIdx {
			segColor = colorWithAlpha(colorTextPrimary, 120)
		}

		// Slim visual pill inside a generous >= 24x24 logical hit area.
		segHit := woxwidget.Gesture{
			ID:     fmt.Sprintf("wrapped-seg-%d", i),
			Cursor: woxui.PointerCursorHand,
			OnHover: func(inside bool) {
				if inside {
					if s.hoveredChapterIdx != idx {
						s.hoveredChapterIdx = idx
						s.invalidate()
					}
				} else if s.hoveredChapterIdx == idx {
					s.hoveredChapterIdx = -1
					s.invalidate()
				}
			},
			OnTap: func() {
				s.goTo(idx)
			},
			Child: woxwidget.Container{
				Width:  26,
				Height: 28,
				Child: woxwidget.Align{
					Horizontal: 0.5,
					Vertical:   0.5,
					Child: woxwidget.Container{
						Width:  22,
						Height: 5,
						Radius: 2.5,
						Color:  segColor,
					},
				},
			},
		}

		rulerSegs = append(rulerSegs, woxcomponent.WoxTooltip(woxcomponent.TooltipProps{
			Key:     woxwidget.Key(fmt.Sprintf("wrapped-seg-tip-%d", i)),
			Message: title,
			Delay:   120 * time.Millisecond,
			Theme:   editionControlTheme(),
			Child:   segHit,
		}))
	}

	leftCluster := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Gap:                10,
		Children: []woxwidget.Widget{
			woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Gap:                0,
				Children:           rulerSegs,
			},
			woxwidget.Text{
				Value: s.chapterTitle(s.currentChapter()),
				Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace},
				Color: colorTextMuted,
			},
		},
	}

	actions := make([]woxwidget.Widget, 0, 4)
	if s.currentChapter() == chapterPostcard {
		copyLabel := s.tr("i18n:ui_wrapped_copy_image")
		if s.copied {
			copyLabel = s.tr("i18n:ui_wrapped_copied")
		}
		actions = append(actions,
			s.outlinePill("wrapped-save", s.tr("i18n:ui_wrapped_save_png"), false, func() {
				s.triggerExport(true)
			}),
			s.outlinePill("wrapped-copy", copyLabel, s.copied, func() {
				s.triggerExport(false)
			}),
		)
	}

	if s.slide > 0 {
		actions = append(actions, s.outlinePill("wrapped-prev", "←", false, func() {
			s.goTo(s.slide - 1)
		}))
	}

	nextLabel := s.tr("i18n:ui_wrapped_continue") + " →"
	if s.slide == 0 && len(s.chapters) > 1 {
		nextLabel = s.tr("i18n:ui_wrapped_start") + " →"
	} else if s.slide == len(s.chapters)-1 {
		nextLabel = s.tr("i18n:ui_wrapped_done")
	}

	actions = append(actions, woxwidget.Gesture{
		ID:     "wrapped-next",
		Cursor: woxui.PointerCursorHand,
		OnTap: func() {
			if !s.capsuleDismissed && s.currentChapter() == chapterCover {
				s.capsuleDismissed = true
				s.navGeneration++
				s.invalidate()
				return
			}
			if s.currentChapter() == chapterCover && !s.handoffPlayed && !s.coverIntroDone {
				s.handoffPlayed = true
				s.coverIntroDone = true
				s.skipSlideAnim = true
				s.navGeneration++
				s.invalidate()
				return
			}
			if s.slide < len(s.chapters)-1 {
				s.goTo(s.slide + 1)
			} else {
				s.flushNote()
				if s.deps.CloseWindow != nil {
					s.deps.CloseWindow()
				}
			}
		},
		Child: woxwidget.Container{
			Padding: woxwidget.Insets{Left: 14, Right: 14, Top: 7, Bottom: 7},
			Radius:  8,
			Color:   colorControlFill,
			Child: woxwidget.Text{
				Value: nextLabel,
				Style: woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold},
				Color: colorControlLabel,
			},
		},
	})

	return woxwidget.Container{
		Width:   width,
		Height:  wrappedui.FooterHeight,
		Padding: woxwidget.Insets{Left: 28, Right: 28},
		Child: woxwidget.Align{
			Horizontal: 0, Vertical: 0.5,
			Child: woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				MainAxisAlignment:  woxwidget.MainAxisSpaceBetween,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					leftCluster,
					woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Gap:                8,
						Children:           actions,
					},
				},
			},
		},
	}
}

func (s *session) outlinePill(id, label string, active bool, onTap func()) woxwidget.Widget {
	border := colorHairline
	textCol := colorTextPrimary
	bg := woxui.Color{}
	if active {
		border = colorAmber
		textCol = colorAmber
		bg = colorWithAlpha(colorAmber, 22)
	}
	return woxwidget.Gesture{
		ID:     id,
		Cursor: woxui.PointerCursorHand,
		OnTap:  onTap,
		Child: woxwidget.Container{
			Padding:     woxwidget.Insets{Left: 11, Right: 11, Top: 6, Bottom: 6},
			Radius:      8,
			Color:       bg,
			BorderWidth: 1,
			BorderColor: border,
			Child: woxwidget.Text{
				Value: label,
				Style: woxui.TextStyle{Size: 12},
				Color: textCol,
			},
		},
	}
}

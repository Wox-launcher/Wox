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
)

const totalSlides = 7

type session struct {
	deps wrappedui.SessionDeps

	slide          int
	slideDirection int // 1 forward, -1 backward
	navGeneration  int
	highlightIdx   int
	privacyMode    bool
	exporting      bool

	capsuleDismissed bool
	handoffPlayed    bool
	copied           bool
	copying          bool
	disposed         bool
	copyResetTimer   *time.Timer

	hoveredDayIdx int
	hoveredHour   int
	hoveredWeek   int
	hoverText     string

	noteController *woxwidget.TextEditingController
	noteFocus      *woxwidget.FocusNode
	lastSavedNote  string
	saveTimer      *time.Timer

	iconCache map[string]*woxui.Image
}

func newSession(deps wrappedui.SessionDeps) *session {
	s := &session{
		deps:             deps,
		slideDirection:   1,
		hoveredDayIdx:    -1,
		hoveredHour:      -1,
		hoveredWeek:      -1,
		capsuleDismissed: strings.TrimSpace(deps.Report.PreviousYearNote) == "",
		noteController:   woxwidget.NewTextEditingController(deps.Report.SavedNote),
		noteFocus:        &woxwidget.FocusNode{},
		lastSavedNote:    deps.Report.SavedNote,
		iconCache:        make(map[string]*woxui.Image),
	}
	return s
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

	if !s.capsuleDismissed && s.slide == 0 {
		if event.Key == woxui.KeyEnter || event.Key == woxui.KeyArrowRight {
			s.capsuleDismissed = true
			s.navGeneration++
			s.invalidate()
			return true
		}
	}

	switch event.Key {
	case woxui.KeyArrowRight, woxui.KeyEnter:
		if s.slide < totalSlides-1 {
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
	if target < 0 || target >= totalSlides || target == s.slide {
		return
	}
	s.flushNote()
	if target > s.slide {
		s.slideDirection = 1
	} else {
		s.slideDirection = -1
	}
	if target != 0 || s.slide == 0 {
		// Only play the Launcher-to-Wrapped handoff once on initial open.
		s.handoffPlayed = true
	}
	s.slide = target
	s.navGeneration++
	s.hoveredDayIdx = -1
	s.hoveredHour = -1
	s.hoveredWeek = -1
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

func (s *session) Build(width, height float32) woxwidget.Widget {
	contentH := max(float32(200), height-wrappedui.FooterHeight)
	playbackID := fmt.Sprintf("slide-%d-%d-%v", s.slide, s.navGeneration, s.capsuleDismissed)

	duration := 1150 * time.Millisecond
	if s.slide == 0 {
		if s.handoffPlayed {
			duration = 850 * time.Millisecond
		} else {
			duration = 5200 * time.Millisecond
		}
	} else if s.slide == totalSlides-1 {
		duration = 1650 * time.Millisecond
	}

	body := woxwidget.TimelineAnimation{
		Key:        woxwidget.Key("wrapped-2026-timeline"),
		PlaybackID: playbackID,
		Duration:   duration,
		Builder: func(elapsed time.Duration) woxwidget.Widget {
			var slideWidget woxwidget.Widget
			switch s.slide {
			case 0:
				slideWidget = s.buildSlide00Cover(width, contentH, elapsed)
			case 1:
				slideWidget = s.buildSlide01Days(width, contentH, elapsed)
			case 2:
				slideWidget = s.buildSlide02Clock(width, contentH, elapsed)
			case 3:
				slideWidget = s.buildSlide03Friends(width, contentH, elapsed)
			case 4:
				slideWidget = s.buildSlide04Tools(width, contentH, elapsed)
			case 5:
				slideWidget = s.buildSlide05Shift(width, contentH, elapsed)
			default:
				slideWidget = s.buildSlide06Postcard(width, contentH, elapsed)
			}

			// Slide entry transition (280ms horizontal sheet glide + fade)
			enterT := easeOutCubic(clamp01(float32(elapsed) / float32(280*time.Millisecond)))
			shiftX := (1 - enterT) * 20 * float32(s.slideDirection)
			if s.slide == 0 && !s.handoffPlayed && s.deps.Handoff.Active && s.capsuleDismissed {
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
	chapterTitles := []string{
		s.tr("i18n:ui_wrapped_ch_00"),
		s.tr("i18n:ui_wrapped_ch_01"),
		s.tr("i18n:ui_wrapped_ch_02"),
		s.tr("i18n:ui_wrapped_ch_03"),
		s.tr("i18n:ui_wrapped_ch_04"),
		s.tr("i18n:ui_wrapped_ch_05"),
		s.tr("i18n:ui_wrapped_ch_06"),
	}

	rulerSegs := make([]woxwidget.Widget, 0, totalSlides)
	for i := 0; i < totalSlides; i++ {
		idx := i
		segColor := colorWithAlpha(colorTextPrimary, 38)
		if i == s.slide {
			segColor = colorAmber
		}
		rulerSegs = append(rulerSegs, woxwidget.Gesture{
			ID:     fmt.Sprintf("wrapped-seg-%d", i),
			Cursor: woxui.PointerCursorHand,
			OnTap: func() {
				s.goTo(idx)
			},
			Child: woxwidget.Container{
				Width:  22,
				Height: 6,
				Radius: 3,
				Color:  segColor,
			},
		})
	}

	leftCluster := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Gap:                12,
		Children: []woxwidget.Widget{
			woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Gap:                5,
				Children:           rulerSegs,
			},
			woxwidget.Text{
				Value: chapterTitles[s.slide],
				Style: woxui.TextStyle{Size: 12, Family: woxui.FontFamilyMonospace},
				Color: colorTextMuted,
			},
		},
	}

	actions := make([]woxwidget.Widget, 0, 3)
	if s.slide == totalSlides-1 {
		copyLabel := s.tr("i18n:ui_wrapped_copy_image")
		if s.copied {
			copyLabel = s.tr("i18n:ui_wrapped_copied")
		}
		actions = append(actions,
			s.outlinePill("wrapped-copy", copyLabel, s.copied, func() {
				if s.copying {
					return
				}
				s.copying = true
				s.exporting = true
				s.flushNote()
				s.invalidate()
				time.AfterFunc(35*time.Millisecond, func() {
					_ = woxui.Post(func() {
						if s.disposed {
							return
						}
						ok := false
						if s.deps.CopyImage != nil {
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
			}),
		)
	}

	if s.slide > 0 {
		actions = append(actions, s.outlinePill("wrapped-prev", "←", false, func() {
			s.goTo(s.slide - 1)
		}))
	}

	nextLabel := s.tr("i18n:ui_wrapped_continue") + " →"
	if s.slide == 0 {
		nextLabel = s.tr("i18n:ui_wrapped_start") + " →"
	} else if s.slide == totalSlides-1 {
		nextLabel = s.tr("i18n:ui_wrapped_done")
	}

	actions = append(actions, woxwidget.Gesture{
		ID:     "wrapped-next",
		Cursor: woxui.PointerCursorHand,
		OnTap: func() {
			if !s.capsuleDismissed && s.slide == 0 {
				s.capsuleDismissed = true
				s.navGeneration++
				s.invalidate()
				return
			}
			if s.slide < totalSlides-1 {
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
	if active {
		border = colorAmber
		textCol = colorAmber
	}
	return woxwidget.Gesture{
		ID:     id,
		Cursor: woxui.PointerCursorHand,
		OnTap:  onTap,
		Child: woxwidget.Container{
			Padding:     woxwidget.Insets{Left: 11, Right: 11, Top: 6, Bottom: 6},
			Radius:      8,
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

// suppress unused warning if component is referenced in slides.go
var _ = woxcomponent.TextFieldProps{}

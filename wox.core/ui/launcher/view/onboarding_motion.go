package view

import (
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A nil motion shows the settled page, including when the OS requests reduced motion.
type onboardingMotion struct {
	elapsedMS int
}

// One clock per page keeps the sequence intact across status, language and theme updates.
func onboardingPageEntrance(props OnboardingProps, step OnboardingStep, height float32) woxwidget.Widget {
	if props.ReducedMotion {
		return onboardingPage(props, step, height)
	}
	const duration = 950 * time.Millisecond
	return woxwidget.TimelineAnimation{
		Key: "onboarding-page", PlaybackID: string(step.ID), Duration: duration,
		Builder: func(elapsed time.Duration) woxwidget.Widget {
			frame := props
			if elapsed < duration {
				frame.motion = &onboardingMotion{elapsedMS: int(elapsed.Milliseconds())}
			}
			return onboardingPage(frame, step, height)
		},
	}
}

func (m *onboardingMotion) progress(startMS, durationMS int) float32 {
	if m == nil {
		return 1
	}
	return min(1, max(0, float32(m.elapsedMS-startMS)/float32(durationMS)))
}

// Only illustrations move. Interactive controls fade in at their final hit targets.
func (m *onboardingMotion) reveal(child woxwidget.Widget, startMS int, rise float32) woxwidget.Widget {
	t := m.progress(startMS, 300)
	if t >= 1 {
		return child
	}
	remaining := (1 - t) * (1 - t) * (1 - t)
	if rise != 0 {
		child = woxwidget.Transform{Matrix: woxui.TranslationTransform(0, rise*remaining), Child: child}
	}
	return woxwidget.Opacity{Value: 1 - remaining, Child: child}
}

// A small overshoot gives icons a soft landing without moving the surrounding row.
func (m *onboardingMotion) pop(child woxwidget.Widget, startMS int) woxwidget.Widget {
	t := m.progress(startMS, 360)
	if t >= 1 {
		return child
	}
	scale := 1 + 0.3*(t-1)*(t-1)*(2.7*t-1)
	return woxwidget.Opacity{Value: min(1, t*3), Child: woxwidget.Transform{
		Matrix: woxui.ScaleTransform(scale, scale), OriginX: 0.5, OriginY: 0.5, Child: child,
	}}
}

// Stagger short lists without extending the page clock for a long catalog.
func (m *onboardingMotion) stagger(rows []woxwidget.Widget, startMS int) {
	if m == nil {
		return
	}
	for i, row := range rows {
		rows[i] = m.reveal(row, startMS+min(i, 5)*65, 0)
	}
}

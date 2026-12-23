package view

import (
	"testing"
	"time"

	woxwidget "wox/ui/widget"
)

// The same page can rebuild as permissions, language and plugin data arrive.
func TestOnboardingEntrancePlayback(t *testing.T) {
	props := OnboardingProps{Width: 1040, Height: 800}
	for _, id := range []OnboardingStepID{StepWelcome, StepPermissions, StepMigrate, StepMainHotkey, StepQueryConcept, StepQueryHotkeys, StepTheme, StepGlance, StepPlugins, StepFinish} {
		t.Run(string(id), func(t *testing.T) {
			step := OnboardingStep{ID: id, Title: "Title"}
			timeline := onboardingPageEntrance(props, step, 660).(woxwidget.TimelineAnimation)
			step.Title = "标题"
			updated := onboardingPageEntrance(props, step, 660).(woxwidget.TimelineAnimation)
			if timeline.PlaybackID != string(id) || updated.PlaybackID != timeline.PlaybackID || updated.Key != timeline.Key || timeline.Loop || timeline.Duration <= 0 {
				t.Fatal("expected finite playback keyed only by step")
			}
			children := func(page woxwidget.Widget) []woxwidget.Widget {
				return page.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
			}
			opening := children(timeline.Builder(50 * time.Millisecond))
			if opening[1].(woxwidget.Opacity).Value <= 0 || opening[3].(woxwidget.Opacity).Value != 0 || opening[4].(woxwidget.Opacity).Value != 0 {
				t.Fatal("title should lead the description and visual")
			}
			static := props
			static.ReducedMotion = true
			for _, page := range []woxwidget.Widget{updated.Builder(updated.Duration), onboardingPageEntrance(static, step, 660)} {
				settled := children(page)
				if settled[1].(woxwidget.TextBlock).Value != step.Title {
					t.Fatal("settled page should show the latest title")
				}
				if _, ok := settled[4].(woxwidget.Align); !ok {
					t.Fatal("settled visual should have no entrance wrapper")
				}
			}
		})
	}
}

func TestOnboardingFinishSequence(t *testing.T) {
	props := OnboardingProps{Labels: map[string]string{"finish.query": "设置"}, GlanceEnabled: true, motion: &onboardingMotion{elapsedMS: 500}}
	visual := onboardingFinishVisual(props, 640, props.Theme.Focus).(woxwidget.Flex)
	stage := visual.Children[0].(woxwidget.Stack)
	query := stage.Children[2].Child.(woxwidget.Align).Child.(woxwidget.Stack)
	text := query.Children[1].Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Text)
	if text.Value != "设" {
		t.Fatalf("partially typed query = %q", text.Value)
	}
	rows := visual.Children[1].(woxwidget.Flex).Children
	checkOpacity := func(i int) float32 {
		return rows[i].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Opacity).Value
	}
	if checkOpacity(0) <= checkOpacity(2) {
		t.Fatal("summary checks should appear in order")
	}
}

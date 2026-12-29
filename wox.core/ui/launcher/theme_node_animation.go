package launcher

import (
	"time"
	"wox/common"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
)

// Active time starts at the first paint, even when the launcher has a wake frame.
type nodePlayback struct {
	clip     *woxview.SpriteClip
	timeline *woxview.Timeline
	start    time.Time
}

// A new event replaces only the pose and sprite clip on the same target. The steady
// clock and the independent overlay/interval slot keep their time origins.
func (l *motionLayer) startAnimation(rule *common.ThemeNodeAnimation) {
	if l.animations == nil {
		l.animations = make(map[string]nodePlayback)
		l.poses = make(map[string]woxview.NodeAnimation)
	}
	run := nodePlayback{timeline: (*woxview.Timeline)(&rule.Timeline)}
	if rule.Clip != "" && l.steady != nil {
		run.clip = l.steady.SpriteClip(rule.Target, rule.Clip)
	}
	l.animations[rule.Target] = run
}

// A fixed opacity multiplier keeps layout intact without a deadline or event slot.
var hiddenNodePose = woxview.NodeAnimation{Timeline: &woxview.Timeline{
	Duration: 1, Keyframes: []woxview.TimelineKeyframe{{Opacity: new(float32)}, {At: 1}},
}}

// Repaint once more at expiry to restore the base pose. A layer with a
// paused or static base scene still needs deadlines for its event clock.
func (l *motionLayer) sampleAnimations(now time.Time, clock *motionClock, r ui.Rect) {
	clear(l.poses)
	for key, run := range l.animations {
		if run.start.IsZero() {
			run.start = now
			l.animations[key] = run
		}
		end := run.start.Add(time.Duration(run.timeline.Duration) * time.Millisecond)
		if !now.Before(end) {
			delete(l.animations, key)
			continue
		}
		elapsed := now.Sub(run.start)
		pose := woxview.NodeAnimation{Timeline: run.timeline, Elapsed: int(elapsed.Milliseconds())}
		wait := run.timeline.NextChange(elapsed, themeFrameInterval)
		due := now.Add(wait)
		if wait <= themeFrameInterval {
			due = clock.nextTick(now)
		}
		if run.clip != nil {
			frame, next := run.clip.FrameAt(elapsed)
			pose.SpriteFrame, pose.OverrideSprite = frame, true
			if next > 0 && now.Add(next).Before(due) {
				due = now.Add(next)
			}
		}
		l.poses[key] = pose
		if end.Before(due) {
			due = end
		}
		clock.request(due, r)
	}
	// State visibility wins over a transient pose for as long as the state lasts.
	if l.state != nil && len(l.state.HiddenTargets) > 0 {
		if l.poses == nil {
			l.poses = make(map[string]woxview.NodeAnimation)
		}
		for _, key := range l.state.HiddenTargets {
			l.poses[key] = hiddenNodePose
		}
	}
}

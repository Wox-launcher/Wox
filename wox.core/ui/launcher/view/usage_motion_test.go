package view

import (
	"testing"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Compare complete frames with the static report so secondary metrics, rankings
// and empty cells cannot move while the primary count and active days appear.
func TestUsageEntrancePlayback(t *testing.T) {
	props := chineseUsageHeaderProps()
	props.Width, props.Height = 956, 760
	props.Theme = woxcomponent.ControlTheme{Text: woxui.Color{R: 245, G: 245, B: 247, A: 255}}
	props.HeatmapAccent = woxui.Color{R: 34, G: 197, B: 94, A: 255}
	props.KPIs = []UsageKPI{{Value: 2000, Primary: true}, {Value: 39}, {Value: 16}, {Value: 1241}}
	props.TopApps = []UsageRankingItem{{Name: "Music", Count: 12}}
	props.TopPlugins = []UsageRankingItem{{Name: "Clipboard", Count: 100}}
	props.Days = []UsageDay{{Date: "2026-12-23"}, {Date: "2026-12-24", Count: 10}, {Date: "2026-12-25", Count: 20}}
	now := time.Unix(100, 0)
	visible := true
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		if !visible {
			return woxwidget.Container{}
		}
		return UsageSettingsView(props)
	})
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.SetAnimationClock(func() time.Time { return now })
	frame := func(ms int) *woxui.DisplayList {
		now = time.Unix(100, 0).Add(time.Duration(ms) * time.Millisecond)
		list := &woxui.DisplayList{}
		host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, PixelSize: woxui.PixelSize{Width: 956, Height: 760}, Scale: 1})
		return list
	}
	settled := frame(0)
	activeDays := props.Days
	props.Days = []UsageDay{{Date: "2026-12-23"}, {Date: "2026-12-24"}, {Date: "2026-12-25"}}
	props.KPIs[0].Value = 0
	opening := frame(100)
	props.KPIs[0].Value = 976
	early := frame(200)
	props.KPIs[0].Value, props.Days, props.AnimateEntrance = 2000, activeDays, true
	if err := frame(1000).Compare(opening); err != nil {
		t.Fatalf("entrance must start when data arrives: %v", err)
	}
	if err := frame(1100).Compare(early); err != nil {
		t.Fatalf("only the primary count should be changing: %v", err)
	}
	if frame(1500).Compare(settled) == nil {
		t.Fatal("the last active day should still be fading in")
	}
	if err := frame(1600).Compare(settled); err != nil {
		t.Fatalf("entrance did not settle to the reduced-motion frame: %v", err)
	}
	props.KPIs[0].Value = 75
	props.Periods[0].Selected = true
	refreshed := frame(1700)
	props.AnimateEntrance = false
	if err := frame(1800).Compare(refreshed); err != nil {
		t.Fatalf("period change replayed the entrance: %v", err)
	}
	visible = false
	frame(1900)
	visible, props.AnimateEntrance = true, true
	props.KPIs[0].Value, props.Periods[0].Selected = 2000, false
	if err := frame(2000).Compare(opening); err != nil {
		t.Fatalf("returning to the tab should start a new entrance: %v", err)
	}
}

// Sparse histories start with their first active day, even if it falls in the last week.
func TestUsageDayReveal(t *testing.T) {
	empty := woxui.Color{R: 245, G: 245, B: 247, A: 18}
	target := woxui.Color{R: 34, G: 197, B: 94, A: 220}
	first := usageDayReveal(empty, target, 300*time.Millisecond, 0, 2)
	last := usageDayReveal(empty, target, 300*time.Millisecond, 1, 2)
	if first.A <= empty.A || first.A >= target.A || last != empty {
		t.Fatalf("expected a staggered reveal, got first %+v last %+v", first, last)
	}
	if got := usageDayReveal(empty, target, 450*time.Millisecond, 0, 1); got != target {
		t.Fatalf("single active day did not settle: %+v", got)
	}
}

package launcher

import (
	"context"
	"net"
	"testing"
	"time"

	"wox/common"
	"wox/internal/rpc"
	launcherview "wox/ui/launcher/view"
)

// The main hotkey and calculator results are observed by the parent launcher.
func TestOnboardingReceivesTutorialProgress(t *testing.T) {
	app := bindTestApp(&App{lifecycleCtx: t.Context()})
	app.uiCall = func(fn func()) error { fn(); return nil }
	c := &app.onboarding
	c.open = true
	for i, step := range c.onboardingSteps() {
		if step.ID == launcherview.StepMainHotkey {
			c.step = i
			break
		}
	}
	left, right := net.Pipe()
	core, guide := rpc.New(left), rpc.New(right)
	defer core.Close()
	defer guide.Close()
	app.bindOnboardingChild(guide)
	go core.Serve()
	go guide.Serve()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := core.Call(ctx, "calculated", true, nil); err != nil {
		t.Fatal(err)
	}
	if c.firstSearchDone {
		t.Fatal("calculation before trying the hotkey counted toward the tutorial")
	}
	if err := core.Call(ctx, "shown", tutorialShow{Source: common.ShowSourceMainHotkey}, nil); err != nil {
		t.Fatal(err)
	}
	if err := core.Call(ctx, "calculated", true, nil); err != nil {
		t.Fatal(err)
	}
	if !c.mainHotkeyTried || !c.firstSearchDone {
		t.Fatal("tutorial did not receive hotkey and calculator events")
	}
}

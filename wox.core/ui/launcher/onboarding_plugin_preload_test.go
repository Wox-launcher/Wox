package launcher

import (
	"context"
	"testing"
	"time"

	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
)

type onboardingPluginStub struct {
	contract.Services
	requests chan bool
}

// The UI callback is held by the test to simulate navigation while metadata is in flight.
func (s *onboardingPluginStub) OnboardingPlugins(_ context.Context, _ string, ids []string, fetchIfMissing bool) ([]contract.OnboardingPlugin, error) {
	s.requests <- fetchIfMissing
	return []contract.OnboardingPlugin{{ID: ids[0], Name: "Awake", IsInstalled: true}}, nil
}

// Navigation must reuse a pending request, and late replies must not replace a newer session.
func TestOnboardingPluginPreload(t *testing.T) {
	service := &onboardingPluginStub{requests: make(chan bool, 8)}
	app := bindTestApp(&App{services: service, lifecycleCtx: t.Context()})
	c := &app.onboarding
	ready := make(chan func(), 8)
	c.runOnUI = func(name string, fn func()) error {
		if name == "apply onboarding plugins" {
			ready <- fn
		} else {
			fn()
		}
		return nil
	}
	next := func(fetchIfMissing bool) func() {
		t.Helper()
		select {
		case apply := <-ready:
			if requested := <-service.requests; requested != fetchIfMissing {
				t.Fatalf("network retry requested = %v, want %v", requested, fetchIfMissing)
			}
			return apply
		case <-time.After(3 * time.Second):
			t.Fatal("timed out loading cards")
			return nil
		}
	}
	c.beginSessionLocked(nil)
	c.refreshOnboardingPlugins(false)
	stale := next(false)
	c.leaveLocked()
	c.beginSessionLocked(nil)
	c.refreshOnboardingPlugins(false)
	apply := next(false)
	stale()
	if len(c.plugins.plugins) != 0 || c.plugins.cancelLoad == nil {
		t.Fatal("late result reached reopened guide")
	}
	var step int
	for i, s := range c.onboardingSteps() {
		if s.ID == launcherview.StepPlugins {
			step = i
			break
		}
	}
	if step == 0 {
		t.Fatal("missing plugin step")
	}
	c.selectOnboardingStep(step)
	apply()
	if len(c.plugins.plugins) != 1 || !c.plugins.plugins[0].IsInstalled || c.plugins.cancelLoad != nil {
		t.Fatal("preload lost during navigation")
	}
	c.selectOnboardingStep(0)
	c.selectOnboardingStep(step)
	if c.plugins.cancelLoad != nil || len(service.requests) != 0 {
		t.Fatal("returning to plugin page started another load")
	}
	c.refreshOnboardingPlugins(false)
	if len(c.plugins.plugins) != 1 {
		t.Fatal("refresh cleared visible cards")
	}
	next(false)()
	c.leaveLocked()
	if len(c.plugins.plugins) != 0 {
		t.Fatal("recommendations survived close")
	}

	// If no card was cached, an explicit visit can retry over the network.
	c.beginSessionLocked(nil)
	c.selectOnboardingStep(step)
	next(true)()
	if len(c.plugins.plugins) != 1 || c.plugins.plugins[0].ID != launcherview.OnboardingAwakeID {
		t.Fatal("retry did not populate the empty page")
	}
	c.leaveLocked()
}

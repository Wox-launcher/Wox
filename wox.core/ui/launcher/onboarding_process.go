package launcher

import (
	"context"
	"errors"
	"strings"
	"time"

	"wox/common"
	"wox/internal/rpc"
	"wox/internal/selfexec"
	"wox/util"
)

const OnboardingHelperTask selfexec.Task = "onboarding"

func RunOnboardingHelper() int { return runManagementHelper(OnboardingHelperTask) }

func (a *App) onboardingPeer() *rpc.Peer {
	if task, p := a.managementPeer(); task == OnboardingHelperTask {
		return p
	}
	return nil
}

type tutorialShow struct {
	Source common.ShowSource
	Query  string
}

// bindOnboardingParent restores the launcher as soon as the guide gives up its window.
func (a *App) bindOnboardingParent(p *rpc.Peer) {
	rpc.Bind(p, "example", func(_ context.Context, text string) (any, error) { return nil, a.onboarding.launchExample(text) })
	rpc.Bind(p, "finished", func(context.Context, struct{}) (any, error) {
		if !a.management.process.Detach(p) {
			return nil, errors.New("onboarding session is no longer active")
		}
		if err := a.reloadLocalSettings(); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "refresh settings after onboarding: "+err.Error())
		}
		return nil, a.onboarding.returnToLauncher()
	})
	rpc.Bind(p, "settings", func(_ context.Context, route settingWindowContext) (any, error) { return nil, a.openSettings(route) })
}

// bindOnboardingChild leaves global hotkeys and the launcher in the parent process.
func (a *App) bindOnboardingChild(p *rpc.Peer) {
	c := &a.onboarding
	c.requestExample = func(text string) error {
		ctx, cancel := a.lifecycleContext()
		defer cancel()
		return p.Call(ctx, "example", text, nil)
	}
	c.finishHelper = a.helper.finish
	c.handoff = func() error {
		a.settingsWindow.pendingSaves.Wait()
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 15*time.Second)
		defer cancel()
		return p.Call(ctx, "finished", struct{}{}, nil)
	}
	rpc.Bind(p, "plugins", func(context.Context, bool) (any, error) {
		return nil, c.runOnUI("refresh onboarding plugins", func() { c.refreshOnboardingPlugins(false) })
	})
	rpc.Bind(p, "focus", func(context.Context, bool) (any, error) { c.refocusIfOpen(); return nil, nil })
	rpc.Bind(p, "shown", func(_ context.Context, v tutorialShow) (any, error) {
		return nil, c.runOnUI("record tutorial hotkey", func() { c.noteLauncherShownOnUI(v.Source, v.Query) })
	})
	rpc.Bind(p, "calculated", func(context.Context, bool) (any, error) {
		return nil, c.runOnUI("record tutorial calculation", func() { c.acknowledgeCalculation() })
	})
}

// closeForReplacement must not mark a dismissed first-run guide as completed.
func (c *onboardingController) closeForReplacement() error {
	var closeErr error
	err := c.runOnUI("replace onboarding", func() {
		if c.completionBlocked() {
			closeErr = errors.New("onboarding is busy")
			return
		}
		if c.view != nil {
			closeErr = c.view.Close()
		}
	})
	return errors.Join(err, closeErr)
}

// Only tutorial hotkey attempts are relevant to the guide. Never forward ordinary searches.
func (a *App) noteTutorialLauncherShown(source common.ShowSource, text string) {
	if p := a.onboardingPeer(); p != nil {
		switch source {
		case common.ShowSourceMainHotkey:
			_ = p.Notify(a.lifecycleCtx, "shown", tutorialShow{Source: source})
		case common.ShowSourceQueryHotkey:
			_ = p.Notify(a.lifecycleCtx, "shown", tutorialShow{Source: source, Query: text})
		}
		return
	}
	a.onboarding.noteLauncherShownOnUI(source, text)
}

// Check the result locally so plugin data never crosses into the tutorial.
func (a *App) noteTutorialResults(text string, results []queryResult) {
	if p := a.onboardingPeer(); p != nil {
		if tutorialCalculation(text, results) {
			_ = p.Notify(a.lifecycleCtx, "calculated", true)
		}
	} else if a.onboarding.open {
		a.onboarding.noteSearchResults(text, results)
	}
}

// Require a real calculator row before acknowledging the exercise.
func tutorialCalculation(text string, results []queryResult) bool {
	if strings.ReplaceAll(text, " ", "") != "1+1" {
		return false
	}
	for _, row := range results {
		if !row.IsGroup && row.Title == "2" {
			return true
		}
	}
	return false
}

package launcher

import (
	"context"
	"testing"

	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

func newTestSecondaryInstance(registry *appInstanceRegistry, sessionID, name string, visible, blurred bool) *App {
	app := bindTestApp(&App{
		isPrimary:        false,
		sessionID:        sessionID,
		instanceName:     name,
		instances:        registry,
		visible:          visible,
		blurredSinceShow: blurred,
		lifecycleCtx:     context.Background(),
	})
	registry.bySessionID[sessionID] = app
	registry.sessionByName[name] = sessionID
	return app
}

func TestToggleVisibleInstanceLifecycleAndFocus(t *testing.T) {
	ctx := context.Background()

	t.Run("missing instance returns open", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultOpen {
			t.Fatalf("got (%v, %v), want (%v, nil)", got, err, contract.InstanceToggleResultOpen)
		}
	})

	t.Run("stale non-live instance is pruned and returns open", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return false }
		newTestSecondaryInstance(registry, "sec-1", "query-hotkey:cmd+esc", true, false)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultOpen {
			t.Fatalf("got (%v, %v), want (%v, nil)", got, err, contract.InstanceToggleResultOpen)
		}
		if _, exists := registry.sessionByName["query-hotkey:cmd+esc"]; exists {
			t.Fatal("stale sessionByName entry was not pruned")
		}
		if _, exists := registry.bySessionID["sec-1"]; exists {
			t.Fatal("stale bySessionID entry was not pruned")
		}
	})

	t.Run("retained hidden secondary returns open", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return true }
		hideCalls := 0
		registry.hideHook = func(*App) error { hideCalls++; return nil }
		newTestSecondaryInstance(registry, "sec-1", "query-hotkey:cmd+esc", false, false)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultOpen || hideCalls != 0 {
			t.Fatalf("got (%v, %v, hide=%d), want (open, nil, 0)", got, err, hideCalls)
		}
	})

	t.Run("visible focused secondary hides", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return true }
		var hidden *App
		registry.hideHook = func(a *App) error {
			hidden = a
			a.visible = false
			a.blurredSinceShow = false
			return nil
		}
		sec := newTestSecondaryInstance(registry, "sec-1", "query-hotkey:cmd+esc", true, false)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultHidden || hidden != sec {
			t.Fatalf("got (%v, %v, hidden=%v), want (hidden, nil, sec)", got, err, hidden)
		}
	})

	t.Run("visible unfocused static secondary focuses first then hides", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return true }
		focusCalls, hideCalls := 0, 0
		registry.focusHook = func(a *App) (bool, error) {
			focusCalls++
			a.blurredSinceShow = false
			return true, nil
		}
		registry.hideHook = func(a *App) error {
			hideCalls++
			a.visible = false
			return nil
		}
		newTestSecondaryInstance(registry, "sec-1", "query-hotkey:cmd+esc", true, true)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultFocused || focusCalls != 1 || hideCalls != 0 {
			t.Fatalf("first toggle = (%v, %v, focus=%d, hide=%d), want (focused, nil, 1, 0)", got, err, focusCalls, hideCalls)
		}

		got, err = registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultHidden || focusCalls != 1 || hideCalls != 1 {
			t.Fatalf("second toggle = (%v, %v, focus=%d, hide=%d), want (hidden, nil, 1, 1)", got, err, focusCalls, hideCalls)
		}
	})

	t.Run("visible unfocused dynamic secondary returns open without hiding or focusing", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return true }
		focusCalls, hideCalls := 0, 0
		registry.focusHook = func(*App) (bool, error) { focusCalls++; return true, nil }
		registry.hideHook = func(*App) error { hideCalls++; return nil }
		newTestSecondaryInstance(registry, "sec-1", "query-hotkey:cmd+esc", true, true)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", false)
		if err != nil || got != contract.InstanceToggleResultOpen || focusCalls != 0 || hideCalls != 0 {
			t.Fatalf("got (%v, %v, focus=%d, hide=%d), want (open, nil, 0, 0)", got, err, focusCalls, hideCalls)
		}
	})

	t.Run("independent named instances toggle separately", func(t *testing.T) {
		registry := newAppInstanceRegistry()
		registry.isLiveHook = func(*App) bool { return true }
		var hiddenNames []string
		registry.hideHook = func(a *App) error {
			hiddenNames = append(hiddenNames, a.instanceName)
			a.visible = false
			return nil
		}
		secA := newTestSecondaryInstance(registry, "sec-a", "query-hotkey:cmd+esc", true, false)
		secB := newTestSecondaryInstance(registry, "sec-b", "query-hotkey:cmd+shift+g", true, false)

		got, err := registry.toggleVisible(ctx, "query-hotkey:cmd+esc", true)
		if err != nil || got != contract.InstanceToggleResultHidden {
			t.Fatalf("toggle A = (%v, %v), want (hidden, nil)", got, err)
		}
		if secA.visible || !secB.visible || len(hiddenNames) != 1 || hiddenNames[0] != "query-hotkey:cmd+esc" {
			t.Fatalf("unexpected state: secA.visible=%t secB.visible=%t hidden=%v", secA.visible, secB.visible, hiddenNames)
		}
	})
}

func TestOnFocusBlurredSinceShowTransitions(t *testing.T) {
	app := bindTestApp(&App{
		isPrimary:    false,
		visible:      true,
		lifecycleCtx: context.Background(),
		show:         showAppParams{HideOnBlur: false},
	})

	app.onFocus(woxui.FocusEvent{Active: false})
	if !app.blurredSinceShow {
		t.Fatal("expected blurredSinceShow=true after blur with HideOnBlur=false")
	}

	app.onFocus(woxui.FocusEvent{Active: true})
	if app.blurredSinceShow {
		t.Fatal("expected blurredSinceShow=false after focus regained")
	}

	app.resultDrag.resultFileDragActive = true
	app.onFocus(woxui.FocusEvent{Active: false})
	if app.blurredSinceShow {
		t.Fatal("expected blurredSinceShow=false while result file drag is active")
	}
	app.resultDrag.resultFileDragActive = false

	app.show.HideOnBlur = true
	app.onFocus(woxui.FocusEvent{Active: false})
	if app.blurredSinceShow {
		t.Fatal("expected blurredSinceShow=false when HideOnBlur=true")
	}
}

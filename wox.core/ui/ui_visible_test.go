package ui

import (
	"context"
	"testing"

	"wox/util"
)

func TestIsVisibleIgnoresSecondarySessionsWithoutSessionID(t *testing.T) {
	impl := &uiImpl{
		isVisible:      false,
		sessionVisible: map[string]bool{"webview-secondary": true},
	}

	if impl.IsVisible(context.Background()) {
		t.Fatal("expected primary-only IsVisible to stay false while only a secondary session is visible")
	}
	if !impl.HasAnyVisibleSession() {
		t.Fatal("expected HasAnyVisibleSession to see the secondary session")
	}

	primaryCtx := util.WithSessionContext(context.Background(), "primary")
	impl.primarySessionID = "primary"
	impl.sessionVisible["primary"] = false
	if impl.IsVisible(primaryCtx) {
		t.Fatal("expected primary session IsVisible to be false")
	}

	impl.isVisible = true
	impl.sessionVisible["primary"] = true
	if !impl.IsVisible(context.Background()) {
		t.Fatal("expected primary-only IsVisible to be true when primary is visible")
	}
	if !impl.IsVisible(primaryCtx) {
		t.Fatal("expected primary session IsVisible to be true")
	}
}

func TestOnboardingRemainsVisibleWhenLauncherHides(t *testing.T) {
	impl := &uiImpl{isVisible: true, isInOnboardingView: true}
	manager := &Manager{ui: impl}

	manager.PostOnHide(context.Background())

	if !impl.isInOnboardingView || !impl.isVisible {
		t.Fatalf("onboarding state after launcher hide = open %v visible %v", impl.isInOnboardingView, impl.isVisible)
	}
	manager.PostOnOnboarding(context.Background(), false)
	if impl.isVisible {
		t.Fatal("closing onboarding must leave the hidden launcher hidden")
	}
}

// A slow query can finish while the launcher is hidden and still belongs to its session.
func TestHiddenSessionKeepsQueryUntilReplacementOrClose(t *testing.T) {
	sessionID := t.Name()
	ctx := util.WithSessionContext(context.Background(), sessionID)
	manager := &Manager{activeQueries: util.NewHashMap[string, context.CancelCauseFunc]()}
	first := manager.replaceSessionQuery(ctx, sessionID, "first")
	manager.PostOnHide(ctx)
	t.Cleanup(manager.cancelHiddenTrim)
	if err := first.Err(); err != nil {
		t.Fatalf("hide interrupted the current query: %v", err)
	}

	next := manager.replaceSessionQuery(ctx, sessionID, "next")
	if context.Cause(first) != errQuerySuperseded {
		t.Fatal("a replacement query must cancel the previous query")
	}
	manager.UnregisterView(sessionID)
	if next.Err() != context.Canceled {
		t.Fatal("closing the session must cancel its current query")
	}
}

func TestSettingsWindowDoesNotMarkLauncherSessionVisible(t *testing.T) {
	impl := &uiImpl{
		primarySessionID: "primary",
		sessionVisible:   map[string]bool{"primary": true},
		isVisible:        true,
	}
	manager := &Manager{ui: impl}
	primaryCtx := util.WithSessionContext(context.Background(), "primary")

	manager.PostOnHide(primaryCtx)
	t.Cleanup(manager.cancelHiddenTrim)
	if impl.IsVisible(primaryCtx) {
		t.Fatal("expected primary launcher session to be hidden after PostOnHide")
	}

	manager.PostOnSetting(primaryCtx, true)
	if impl.IsVisible(primaryCtx) {
		t.Fatal("opening settings must not mark the hidden primary launcher session visible")
	}
	if !impl.IsVisible(context.Background()) || !impl.HasAnyVisibleSession() {
		t.Fatal("expected app-level visibility to stay true while settings is open")
	}

	manager.PostOnSetting(primaryCtx, false)
	if impl.IsVisible(primaryCtx) || impl.IsVisible(context.Background()) {
		t.Fatal("closing settings must leave hidden launcher hidden")
	}
}

// Late delivery after a window closes and external requests must never reach the primary view.
func TestHeadlessAndUnknownSessionsDoNotTargetPrimary(t *testing.T) {
	primary := &toolbarWarningTestView{id: "primary"}
	m := &Manager{primaryView: primary}
	if m.getViewForSession("api-test") != nil || m.getViewForSession("destroyed") != nil {
		t.Fatal("unexpected fallback to primary")
	}
	if m.getViewForSession("") != primary || m.getViewForSession("core-hotkey") != primary {
		t.Fatal("core UI routing changed")
	}
	impl := &uiImpl{isVisible: true}
	ctx := util.WithSessionContext(t.Context(), "api-test")
	if impl.IsVisible(ctx) {
		t.Fatal("headless session inherited launcher visibility")
	}
}

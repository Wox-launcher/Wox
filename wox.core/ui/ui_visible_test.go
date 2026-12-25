package ui

import (
	"context"
	"testing"

	"wox/util"
)

func TestIsVisibleIgnoresSecondarySessionsWithoutSessionID(t *testing.T) {
	impl := &uiImpl{}
	impl.registerPrimary("primary")
	impl.setLauncherVisible("webview-secondary", true)

	if impl.IsVisible(context.Background()) {
		t.Fatal("expected primary-only IsVisible to stay false while only a secondary session is visible")
	}
	if !impl.HasAnyVisibleSession() {
		t.Fatal("expected HasAnyVisibleSession to see the secondary session")
	}

	primaryCtx := util.WithSessionContext(context.Background(), "primary")
	if impl.IsVisible(primaryCtx) {
		t.Fatal("expected primary session IsVisible to be false")
	}

	impl.setLauncherVisible("primary", true)
	if !impl.IsVisible(context.Background()) {
		t.Fatal("expected primary-only IsVisible to be true when primary is visible")
	}
	if !impl.IsVisible(primaryCtx) {
		t.Fatal("expected primary session IsVisible to be true")
	}
}

func TestOnboardingRemainsVisibleWhenLauncherHides(t *testing.T) {
	impl := &uiImpl{}
	impl.setLauncherVisible("", true)
	impl.setOnboardingOpen(true)
	manager := &Manager{ui: impl}

	manager.PostOnHide(context.Background())

	t.Cleanup(manager.cancelHiddenTrim)
	if !impl.IsVisible(context.Background()) {
		t.Fatal("onboarding must remain visible after launcher hide")
	}
	manager.PostOnOnboarding(context.Background(), false)
	if impl.IsVisible(context.Background()) {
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
	impl := &uiImpl{}
	impl.registerPrimary("primary")
	impl.setLauncherVisible("primary", true)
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

	impl.setRecording(true)
	impl.setLauncherVisible("primary", true)
	manager.PostOnHide(primaryCtx)
	if !impl.IsInSettingView() || !impl.IsVisible(context.Background()) || !manager.isHotkeyRecordingActive() || impl.IsVisible(primaryCtx) {
		t.Fatal("launcher show/hide changed the independent settings window or recorder")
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
	impl := &uiImpl{}
	impl.setLauncherVisible("", true)
	ctx := util.WithSessionContext(t.Context(), "api-test")
	if impl.IsVisible(ctx) {
		t.Fatal("headless session inherited launcher visibility")
	}
}

// A late close notification belongs to the old window, not the current recorder.
func TestWindowStateLateClosePreservesRecording(t *testing.T) {
	impl := &uiImpl{}
	manager := &Manager{ui: impl}
	ctx := t.Context()
	manager.PostOnSetting(ctx, true)
	manager.PostOnOnboarding(ctx, true)
	impl.setRecording(true)
	manager.PostOnSetting(ctx, false)
	if !manager.isHotkeyRecordingActive() {
		t.Fatal("late settings close stopped onboarding recording")
	}

	manager.PostOnSetting(ctx, true)
	impl.setRecording(true)
	manager.PostOnOnboarding(ctx, false)
	if !manager.isHotkeyRecordingActive() {
		t.Fatal("late onboarding close stopped settings recording")
	}
	manager.PostOnSetting(ctx, false)
	manager.PostOnSetting(ctx, true)
	if manager.isHotkeyRecordingActive() {
		t.Fatal("closing the recording window must clear its recorder")
	}
}

// TestWindowStateConcurrentNotifications exercises plugin and hotkey readers
// while the event loop changes both session and management-window visibility.
func TestWindowStateConcurrentNotifications(t *testing.T) {
	impl := &uiImpl{}
	impl.registerPrimary("primary")
	manager := &Manager{ui: impl}
	ctx := t.Context()
	primary := util.WithSessionContext(ctx, "primary")
	secondary := util.WithSessionContext(ctx, "secondary")
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 256 {
			_ = impl.IsVisible(ctx)
			_ = impl.IsVisible(primary)
			_ = impl.IsVisible(secondary)
			_ = impl.HasAnyVisibleSession()
			_ = impl.IsInSettingView()
			_ = manager.isHotkeyRecordingActive()
		}
	}()
	for range 16 {
		manager.PostOnShow(primary)
		manager.PostOnShow(secondary)
		manager.PostOnSetting(ctx, true)
		// Avoid installing a process-wide native keyboard hook in the test.
		impl.setRecording(true)
		manager.PostOnHide(primary)
		manager.PostOnOnboarding(ctx, true)
		manager.PostOnSetting(ctx, false)
		if _, err := manager.PostOnHotkeyRecording(ctx, false, "", nil); err != nil {
			t.Fatal(err)
		}
		manager.PostOnOnboarding(ctx, false)
		manager.PostOnHide(secondary)
	}
	t.Cleanup(manager.cancelHiddenTrim)
	<-done
	if impl.HasAnyVisibleSession() || impl.IsInSettingView() || manager.isHotkeyRecordingActive() {
		t.Fatal("window state did not settle after all windows closed")
	}
}

// A late disconnect must never stop a recording that the guide has taken over.
func TestSettingsDisconnectReleasesOnlyItsRecorder(t *testing.T) {
	var state windowState
	state.setSettingsOpen(true)
	state.setRecording(true)
	if !state.setSettingsOpen(false) || state.recordingActive() || state.setSettingsOpen(false) {
		t.Fatal("settings recorder should be released exactly once")
	}
	state.setSettingsOpen(true)
	state.setOnboardingOpen(true)
	state.setRecording(true)
	if state.setSettingsOpen(false) || !state.recordingActive() {
		t.Fatal("settings disconnect interrupted onboarding")
	}
}

// A delayed exit from the guide must preserve a new Settings recording.
func TestOnboardingDisconnectReleasesOnlyItsRecorder(t *testing.T) {
	var state windowState
	state.setOnboardingOpen(true)
	state.setRecording(true)
	if !state.setOnboardingOpen(false) || state.recordingActive() || state.setOnboardingOpen(false) {
		t.Fatal("onboarding recorder should be released exactly once")
	}
	state.setOnboardingOpen(true)
	state.setSettingsOpen(true)
	state.setRecording(true)
	if state.setOnboardingOpen(false) || !state.recordingActive() {
		t.Fatal("onboarding disconnect interrupted settings")
	}
}

//go:build wox_ui_smoke

package shell

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"wox/setting"
	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	shellPreviewHotkeyChord     = "ctrl+shift+f11"
	shellPreviewHotkeyInstance  = "query-hotkey:" + shellPreviewHotkeyChord
	shellPreviewQuery           = "> "
	shellPreviewPresetWebPanel  = "query-hotkey-preset-web-panel"
	shellPreviewHideTagsFieldID = "form-table-row-field-7"
)

// Test012LauncherShellPreviewQuery verifies preview-only shell query hotkeys hide shell footer chrome, support hiding preview tags, auto-focus the terminal, and dismiss on Escape.
// Flow: seed a Preview Query hotkey for "> " -> trigger it with preview tags visible -> verify hidden bottom toolbar, auto-focus, live command execution, Shift+Esc, Find+Esc, and plain Esc dismissal -> enable Hide Preview Tags in Hotkey settings -> trigger it again and verify preview tags are omitted and Esc still closes the window.
// Evidence: live secondary window semantics, reopened Settings state, and lifecycle transitions confirm preview tags toggle on/off, shell status/action icons stay hidden, interactive command output appears without manual focus, and plain Esc hides the preview window.
func Test012LauncherShellPreviewQuery(t *testing.T) {
	const screenID = "shell-interactive-screen"
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		t.Cleanup(func() {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), smoke.CaseTimeout)
			defer cancel()
			_ = client.FocusInstance(cleanupCtx, "primary")
			removeShellPreviewQueryHotkey(t, client)
		})
		removeShellPreviewQueryHotkey(t, client)

		if err := client.UpsertQueryHotkey(ctx, setting.QueryHotkey{
			Name:            "Shell Preview Smoke",
			Hotkey:          shellPreviewHotkeyChord,
			Query:           shellPreviewQuery,
			HideQueryBox:    true,
			HideToolbar:     true,
			HideResults:     true,
			HidePreviewTags: false,
			Position:        setting.QueryHotkeyPositionCenter,
			Width:           500,
			MaxResultCount:  12,
		}); err != nil {
			t.Fatalf("seed preview query hotkey: %v", err)
		}

		triggerShellPreviewQuery(t, ctx, client)

		// Default Preview Query shows preview tags, hides the shell footer/icon bar, and auto-focuses the terminal.
		snapshot := waitForShellPreviewScreen(t, ctx, client, screenID, true)
		assertShellPreviewChromeHidden(t, snapshot)

		// Type immediately into the auto-focused terminal without clicking or pressing Enter first.
		command := "printf '%s%s\\n' wox-preview- ready"
		if runtime.GOOS == "windows" {
			command = "Write-Output ('wox-preview-' + 'ready')"
		}
		if err := client.EnterText(ctx, command); err != nil {
			t.Fatalf("type into preview-only terminal: %v", err)
		}
		if err := client.PressKey(ctx, woxui.KeyEnter, 0); err != nil {
			t.Fatalf("submit command in preview-only terminal: %v", err)
		}
		if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
			node, found := automationdriver.Find(snapshot, screenID)
			return found && node.Focused && strings.Contains(node.Value, "wox-preview-ready"),
				fmt.Sprintf("found=%t focused=%t value=%q", found, node.Focused, node.Value)
		}); err != nil {
			t.Fatalf("wait for preview-only terminal output: %v", err)
		}

		// Shift+Esc stays inside the terminal without closing the preview window.
		if err := client.PressKey(ctx, woxui.KeyEscape, woxui.KeyModifierShift); err != nil {
			t.Fatalf("press Shift+Esc in preview-only terminal: %v", err)
		}
		if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
			node, found := automationdriver.Find(snapshot, screenID)
			return found && node.Focused, fmt.Sprintf("found=%t focused=%t", found, node.Focused)
		}); err != nil {
			t.Fatalf("verify terminal kept focus after Shift+Esc: %v", err)
		}

		// Find shortcut opens only the search bar; Esc closes Find and returns focus to the terminal.
		findModifiers := woxui.KeyModifierControl | woxui.KeyModifierShift
		if runtime.GOOS == "darwin" {
			findModifiers = woxui.KeyModifierMeta | woxui.KeyModifierShift
		}
		if err := client.PressKey(ctx, woxui.Key("f"), findModifiers); err != nil {
			t.Fatalf("open Find in preview-only terminal: %v", err)
		}
		findSnapshot, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
			node, found := automationdriver.FindByAutomationIDPrefix(snapshot, "terminal-search-input-")
			return found && node.Focused, fmt.Sprintf("findFound=%t focused=%t", found, node.Focused)
		})
		if err != nil {
			t.Fatalf("wait for terminal Find input: %v", err)
		}
		assertShellPreviewChromeHidden(t, findSnapshot)

		if err := client.PressKey(ctx, woxui.KeyEscape, 0); err != nil {
			t.Fatalf("close Find with Esc: %v", err)
		}
		if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
			_, searchFound := automationdriver.FindByAutomationIDPrefix(snapshot, "terminal-search-input-")
			screen, screenFound := automationdriver.Find(snapshot, screenID)
			return !searchFound && screenFound && screen.Focused,
				fmt.Sprintf("searchFound=%t screenFound=%t focused=%t", searchFound, screenFound, screen.Focused)
		}); err != nil {
			t.Fatalf("wait for Find to close and restore terminal focus: %v", err)
		}

		// Plain Esc dismisses the preview-only terminal window.
		dismissShellPreviewQueryWithEscape(t, ctx, client)

		// Triggering the same preview query hotkey again hides/closes it, and a third trigger reopens it cleanly.
		triggerShellPreviewQuery(t, ctx, client)
		waitForShellPreviewScreen(t, ctx, client, screenID, true)
		if err := client.TriggerQueryHotkey(ctx, shellPreviewHotkeyChord); err != nil {
			t.Fatalf("toggle off preview query hotkey %q: %v", shellPreviewHotkeyChord, err)
		}
		if _, err := client.WaitForWindowState(ctx, shellPreviewHotkeyInstance, func(state automationdriver.WindowState) bool {
			return !state.Visible
		}); err != nil {
			t.Fatalf("wait for preview query window %q to close on second hotkey press: %v", shellPreviewHotkeyInstance, err)
		}
		if err := client.FocusInstance(ctx, "primary"); err != nil {
			t.Fatalf("restore automation focus to primary after hotkey toggle off: %v", err)
		}

		// Enable Hide Preview Tags through Hotkey settings, verify persistence on reopen, and confirm tags disappear.
		enableHidePreviewTagsInSettings(t, ctx, client)
		triggerShellPreviewQuery(t, ctx, client)
		hiddenSnapshot := waitForShellPreviewScreen(t, ctx, client, screenID, false)
		assertShellPreviewChromeHidden(t, hiddenSnapshot)
		dismissShellPreviewQueryWithEscape(t, ctx, client)
	})
}

func enableHidePreviewTagsInSettings(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	openHotkeySettingsForShellPreview(t, ctx, client)
	rowIndex := waitForShellPreviewQueryHotkeyRow(t, ctx, client)
	editID := fmt.Sprintf("%s-row-%d-edit", smoke.QueryHotkeyTableID, rowIndex)
	if err := client.Perform(ctx, editID, woxui.AccessibilityActionActivate, ""); err != nil {
		t.Fatalf("edit query hotkey row %d: %v", rowIndex, err)
	}
	if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
		preset, presetFound := automationdriver.Find(snapshot, shellPreviewPresetWebPanel)
		hideTags, hideTagsFound := automationdriver.Find(snapshot, shellPreviewHideTagsFieldID)
		return presetFound && preset.Selected && hideTagsFound && !hideTags.Checked,
			fmt.Sprintf("presetSelected=%t hideTagsFound=%t checked=%t", preset.Selected, hideTagsFound, hideTags.Checked)
	}); err != nil {
		t.Fatalf("wait for Preview Query hotkey editor: %v", err)
	}
	if err := client.Perform(ctx, shellPreviewHideTagsFieldID, woxui.AccessibilityActionToggle, ""); err != nil {
		t.Fatalf("toggle Hide Preview Tags checkbox: %v", err)
	}
	if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
		hideTags, found := automationdriver.Find(snapshot, shellPreviewHideTagsFieldID)
		return found && hideTags.Checked, fmt.Sprintf("found=%t checked=%t", found, hideTags.Checked)
	}); err != nil {
		t.Fatalf("wait for Hide Preview Tags checked: %v", err)
	}
	if err := client.Perform(ctx, "form-table-row-save", woxui.AccessibilityActionActivate, ""); err != nil {
		t.Fatalf("save query hotkey with HidePreviewTags enabled: %v", err)
	}
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		_, editing := automationdriver.Find(snapshot, "form-table-row-save")
		_, saved := shellPreviewQueryHotkeyRowIndex(snapshot, shellPreviewHotkeyChord)
		return !editing && saved
	}); err != nil {
		t.Fatalf("wait for saved query hotkey: %v", err)
	}

	// Reopen the saved row to prove Preview Query preset and HidePreviewTags persisted cleanly.
	openHotkeySettingsForShellPreview(t, ctx, client)
	rowIndex = waitForShellPreviewQueryHotkeyRow(t, ctx, client)
	editID = fmt.Sprintf("%s-row-%d-edit", smoke.QueryHotkeyTableID, rowIndex)
	if err := client.Perform(ctx, editID, woxui.AccessibilityActionActivate, ""); err != nil {
		t.Fatalf("reopen query hotkey row %d: %v", rowIndex, err)
	}
	if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
		preset, presetFound := automationdriver.Find(snapshot, shellPreviewPresetWebPanel)
		hideTags, hideTagsFound := automationdriver.Find(snapshot, shellPreviewHideTagsFieldID)
		return presetFound && preset.Selected && hideTagsFound && hideTags.Checked,
			fmt.Sprintf("presetSelected=%t hideTagsFound=%t checked=%t", preset.Selected, hideTagsFound, hideTags.Checked)
	}); err != nil {
		t.Fatalf("verify persisted Preview Query preset and HidePreviewTags: %v", err)
	}
	if err := client.Perform(ctx, "form-table-row-cancel", woxui.AccessibilityActionActivate, ""); err != nil {
		t.Fatalf("close reopened query hotkey editor: %v", err)
	}
	if err := client.Hide(ctx); err != nil {
		t.Fatalf("hide settings after verifying HidePreviewTags: %v", err)
	}
}

func openHotkeySettingsForShellPreview(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if err := client.FocusInstance(ctx, "primary"); err != nil {
		t.Fatalf("focus primary before hotkey settings: %v", err)
	}
	if err := client.Hide(ctx); err != nil {
		t.Fatalf("hide before hotkey settings: %v", err)
	}
	if err := client.OpenSettings(ctx, "/hotkeys"); err != nil {
		t.Fatalf("open Hotkey settings: %v", err)
	}
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		add, found := automationdriver.Find(snapshot, smoke.QueryHotkeyTableID+"-add")
		return found && add.Enabled
	}); err != nil {
		t.Fatalf("wait for query hotkey table: %v", err)
	}
}

func triggerShellPreviewQuery(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if err := client.TriggerQueryHotkey(ctx, shellPreviewHotkeyChord); err != nil {
		t.Fatalf("trigger query hotkey %q: %v", shellPreviewHotkeyChord, err)
	}
	if _, err := client.WaitForWindowState(ctx, shellPreviewHotkeyInstance, func(state automationdriver.WindowState) bool {
		return state.Exists && state.Visible
	}); err != nil {
		t.Fatalf("wait for preview query window %q: %v", shellPreviewHotkeyInstance, err)
	}
	if err := client.FocusInstance(ctx, shellPreviewHotkeyInstance); err != nil {
		t.Fatalf("focus preview query window %q: %v", shellPreviewHotkeyInstance, err)
	}
}

func waitForShellPreviewScreen(t *testing.T, ctx context.Context, client *automationdriver.Client, screenID string, wantTags bool) woxwidget.AutomationSnapshot {
	t.Helper()
	snapshot, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
		screen, screenFound := automationdriver.Find(snapshot, screenID)
		_, tagFound := automationdriver.FindByAutomationIDPrefix(snapshot, "preview-tag-")
		return screenFound && screen.Focused && screen.Value != "" && tagFound == wantTags,
			fmt.Sprintf("screenFound=%t focused=%t valueLen=%d tagFound=%t wantTags=%t", screenFound, screen.Focused, len(screen.Value), tagFound, wantTags)
	})
	if err != nil {
		t.Fatalf("wait for preview-only shell screen (wantTags=%t): %v", wantTags, err)
	}
	assertShellSnapshot(t, snapshot)
	return snapshot
}

func assertShellPreviewChromeHidden(t *testing.T, snapshot woxwidget.AutomationSnapshot) {
	t.Helper()
	if _, found := automationdriver.Find(snapshot, "launcher.query.input"); found {
		t.Fatalf("preview-only shell unexpectedly exposed query input: %s", automationdriver.DescribeSnapshot(snapshot))
	}
	if _, found := automationdriver.Find(snapshot, "launcher.preview.terminal.status"); found {
		t.Fatalf("preview-only shell unexpectedly exposed bottom status/hint row: %s", automationdriver.DescribeSnapshot(snapshot))
	}
	if _, found := automationdriver.FindByAutomationIDPrefix(snapshot, "terminal-search-open-"); found {
		t.Fatalf("preview-only shell unexpectedly exposed Find icon button: %s", automationdriver.DescribeSnapshot(snapshot))
	}
	if _, found := automationdriver.FindByAutomationIDPrefix(snapshot, "terminal-fullscreen-"); found {
		t.Fatalf("preview-only shell unexpectedly exposed Fullscreen icon button: %s", automationdriver.DescribeSnapshot(snapshot))
	}
}

func dismissShellPreviewQueryWithEscape(t *testing.T, ctx context.Context, client *automationdriver.Client) {
	t.Helper()
	if err := client.PressKey(ctx, woxui.KeyEscape, 0); err != nil {
		t.Fatalf("press Escape in preview-only shell: %v", err)
	}
	if _, err := client.WaitForWindowState(ctx, shellPreviewHotkeyInstance, func(state automationdriver.WindowState) bool {
		return !state.Visible
	}); err != nil {
		t.Fatalf("wait for preview query window %q to close on Escape: %v", shellPreviewHotkeyInstance, err)
	}
	if err := client.FocusInstance(ctx, "primary"); err != nil {
		t.Fatalf("restore automation focus to primary: %v", err)
	}
}

func removeShellPreviewQueryHotkey(t *testing.T, client *automationdriver.Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), smoke.CaseTimeout)
	defer cancel()
	openHotkeySettingsForShellPreview(t, ctx, client)
	for {
		snapshot, err := client.Snapshot(ctx)
		if err != nil {
			t.Fatalf("read query hotkey rows during cleanup: %v", err)
		}
		rowIndex, found := shellPreviewQueryHotkeyRowIndex(snapshot, shellPreviewHotkeyChord)
		if !found {
			break
		}
		smoke.RemoveApplicationTableRow(t, ctx, client, smoke.QueryHotkeyTableID, rowIndex)
	}
	if err := client.Hide(ctx); err != nil {
		t.Fatalf("hide after removing query hotkey: %v", err)
	}
}

func waitForShellPreviewQueryHotkeyRow(t *testing.T, ctx context.Context, client *automationdriver.Client) int {
	t.Helper()
	var rowIndex int
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		index, found := shellPreviewQueryHotkeyRowIndex(snapshot, shellPreviewHotkeyChord)
		if found {
			rowIndex = index
		}
		return found
	}); err != nil {
		t.Fatalf("wait for query hotkey row %q: %v", shellPreviewHotkeyChord, err)
	}
	return rowIndex
}

func shellPreviewQueryHotkeyRowIndex(snapshot woxwidget.AutomationSnapshot, hotkey string) (int, bool) {
	prefix := smoke.QueryHotkeyTableID + "-row-"
	const suffix = "-cell-1"
	for _, node := range snapshot.Tree.Nodes {
		if !strings.HasPrefix(node.AutomationID, prefix) || !strings.HasSuffix(node.AutomationID, suffix) {
			continue
		}
		if !strings.EqualFold(node.Value, hotkey) {
			continue
		}
		middle := strings.TrimSuffix(strings.TrimPrefix(node.AutomationID, prefix), suffix)
		index, err := strconv.Atoi(middle)
		if err != nil {
			continue
		}
		return index, true
	}
	return 0, false
}

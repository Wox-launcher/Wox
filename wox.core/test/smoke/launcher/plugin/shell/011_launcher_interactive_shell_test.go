//go:build wox_ui_smoke

package shell

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Test011LauncherInteractiveShell verifies the unified Ghostty flow:
// - New Shell stays alive across row switches and window hides
// - Commands typed inside New Shell record unified per-command history rows
// - Selecting any history row previews its output immediately without PluginPreview hijacking
// - Direct > commands execute in Ghostty and search matches history below direct execute
func Test011LauncherInteractiveShell(t *testing.T) {
	const screenID = "shell-interactive-screen"
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		setQuery := func(query string) {
			t.Helper()
			if err := client.Perform(ctx, "launcher.query.input", woxui.AccessibilityActionSetValue, query); err != nil {
				t.Fatalf("set query %q: %v", query, err)
			}
		}
		waitForNode := func(id string, predicate func(woxui.AccessibilityNode) bool) woxui.AccessibilityNode {
			t.Helper()
			var node woxui.AccessibilityNode
			if _, err := client.WaitForReason(ctx, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
				var found bool
				node, found = automationdriver.Find(snapshot, id)
				return found && predicate(node), fmt.Sprintf("label=%q description=%q focused=%t value=%q", node.Label, node.Description, node.Focused, node.Value)
			}); err != nil {
				t.Fatalf("wait for %s: %v", id, err)
			}
			return node
		}
		key := func(key woxui.Key, modifiers woxui.KeyModifiers) {
			t.Helper()
			if err := client.PressKey(ctx, key, modifiers); err != nil {
				t.Fatalf("press %s: %v", key, err)
			}
		}

		setQuery("> ")
		waitForNode(screenID, func(node woxui.AccessibilityNode) bool { return !node.Focused && node.Value != "" })
		waitForNode("launcher.query.input", func(node woxui.AccessibilityNode) bool { return node.Focused })

		// Enter focuses New Shell.
		key(woxui.KeyEnter, 0)
		waitForNode(screenID, func(node woxui.AccessibilityNode) bool { return node.Focused && node.Value != "" })

		command := func(unix, windows string) string {
			t.Helper()
			value := unix
			if runtime.GOOS == "windows" {
				value = windows
			}
			if err := client.EnterText(ctx, value); err != nil {
				t.Fatalf("type into terminal: %v", err)
			}
			key(woxui.KeyEnter, 0)
			return value
		}
		waitForOutput := func(value string) {
			t.Helper()
			waitForNode(screenID, func(node woxui.AccessibilityNode) bool { return strings.Contains(node.Value, value) })
		}

		// Run two commands inside New Shell and verify shell state persists.
		firstCmd := command("wox_session_test=wox-live-''value; printf '%s%s\\n' wox-first- output",
			"$woxSessionTest = 'wox-live-' + 'value'; Write-Output ('wox-first-' + 'output')")
		waitForOutput("wox-first-output")

		secondCmd := command("printf '%s\\n' \"$wox_session_test\"", "Write-Output $woxSessionTest")
		waitForOutput("wox-live-value")

		// Shift+Esc stays inside terminal; plain Esc returns focus to the query box.
		key(woxui.KeyEscape, woxui.KeyModifierShift)
		waitForNode(screenID, func(node woxui.AccessibilityNode) bool { return node.Focused })
		key(woxui.KeyEscape, 0)
		waitForNode("launcher.query.input", func(node woxui.AccessibilityNode) bool { return node.Focused && node.Value == "> " })

		// Re-querying "> " confirms interactive shell commands do not pollute the left history list.
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, ">")
		snapshot := smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "> ")
		if _, found := shellResult(snapshot, firstCmd); found {
			t.Fatal("interactive shell command unexpectedly appeared in left history")
		}
		if _, found := shellResult(snapshot, secondCmd); found {
			t.Fatal("interactive shell command unexpectedly appeared in left history")
		}

		// Hiding and re-showing Wox keeps the default interactive Shell alive with its previous state.
		if err := client.Hide(ctx); err != nil {
			t.Fatalf("hide launcher: %v", err)
		}
		smoke.ShowLauncher(t, ctx, client)
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "> ")
		waitForNode(screenID, func(node woxui.AccessibilityNode) bool {
			return !node.Focused && strings.Contains(node.Value, "wox-live-value")
		})

		// Direct > command executes in Ghostty, records history, and previews immediately on selection.
		setQuery("> echo wox-unified-oneshot")
		waitForShellResult(t, ctx, client, "echo wox-unified-oneshot")
		key(woxui.KeyEnter, 0)
		waitForTerminalStatus(t, ctx, client, "completed")
		waitForNode("launcher.preview.terminal.output", func(node woxui.AccessibilityNode) bool {
			return strings.Contains(node.Value, "wox-unified-oneshot")
		})

		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "> ")
		oneShotRow := waitForShellResult(t, ctx, client, "echo wox-unified-oneshot")
		selectShellResult(t, ctx, client, oneShotRow)
		waitForNode("launcher.preview.terminal.output", func(node woxui.AccessibilityNode) bool {
			return strings.Contains(node.Value, "wox-unified-oneshot")
		})
	})
}

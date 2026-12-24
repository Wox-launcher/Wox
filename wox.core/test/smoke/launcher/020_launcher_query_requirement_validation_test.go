//go:build wox_ui_smoke

package query

import (
	"context"
	"strings"
	"testing"

	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	queryRequirementValidationTrigger    = "qreqval"
	queryRequirementValidationPluginID   = "com.wox.smoke.queryrequirement.validation"
	queryRequirementValidationReadyTitle = "query requirement ready:"
	queryRequirementValidationPluginFile = "Wox.Plugin.SmokeQueryRequirementValidation.py"
)

// Test020LauncherQueryRequirementValidation verifies saving the setup form with an empty required field stays on the form and shows the validator error.
// Flow: query a plugin requiring accessKey -> enter the form -> submit the empty field.
// Evidence: the form remains visible, the plugin query result does not appear, and the empty field shows its validator error.
func Test020LauncherQueryRequirementValidation(t *testing.T) {
	writeQueryRequirementPlugin(t, queryRequirementValidationPluginFile, queryRequirementAnyQueryPluginSource(queryRequirementValidationPluginID, "Query Requirement Validation Smoke", queryRequirementValidationTrigger))
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		blocked := waitForQueryRequirementForm(t, ctx, client, queryRequirementValidationTrigger+" ")
		smoke.AssertNoDiagnostics(t, blocked)

		if _, duplicate := automationdriver.Find(blocked, "requirement-form-save"); duplicate {
			t.Fatal("inline save is still visible alongside the toolbar action")
		}
		if _, found := automationdriver.Find(blocked, queryRequirementConfigureID); !found {
			t.Fatal("expected Configure while typing a query")
		}
		if err := client.PressKey(ctx, woxui.KeyTab, 0); err != nil {
			t.Fatalf("press Tab in query: %v", err)
		}
		if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
			query, found := automationdriver.Find(snapshot, "launcher.query.input")
			_, configure := automationdriver.Find(snapshot, queryRequirementConfigureID)
			return found && query.Focused && configure
		}); err != nil {
			t.Fatalf("Tab should stay in the query: %v", err)
		}
		if err := client.PressKey(ctx, woxui.KeyEnter, 0); err != nil {
			t.Fatalf("enter query requirement form: %v", err)
		}
		waitForRequirementFocus(t, ctx, client, queryRequirementFieldID)
		if err := client.Perform(ctx, "result-toolbar-more", woxui.AccessibilityActionActivate, ""); err != nil {
			t.Fatalf("open actions while editing: %v", err)
		}
		if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
			_, found := automationdriver.Find(snapshot, "action-requirement-form-save")
			return found
		}); err != nil {
			t.Fatalf("expected Save in the action panel: %v", err)
		}
		if err := client.PressKey(ctx, woxui.KeyEscape, 0); err != nil {
			t.Fatalf("close actions: %v", err)
		}
		waitForRequirementFocus(t, ctx, client, queryRequirementFieldID)
		if err := client.PressKey(ctx, woxui.KeyEnter, 0); err != nil {
			t.Fatalf("save empty query requirement settings: %v", err)
		}
		snapshot, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
			errorNode, found := automationdriver.Find(snapshot, queryRequirementErrorID)
			return found && strings.TrimSpace(errorNode.Value) != "" && queryRequirementFormVisible(snapshot)
		})
		if err != nil {
			current, snapErr := client.Snapshot(ctx)
			if snapErr != nil {
				t.Fatalf("wait for query requirement validation error: %v", err)
			}
			t.Fatalf("wait for query requirement validation error: %s: %v", describeQueryRequirementSnapshot(current), err)
		}
		if smoke.HasLauncherResultLabel(snapshot, queryRequirementValidationReadyTitle) {
			t.Fatalf("empty save exposed the plugin result %q", queryRequirementValidationReadyTitle)
		}
		smoke.AssertNoDiagnostics(t, snapshot)
	})
}

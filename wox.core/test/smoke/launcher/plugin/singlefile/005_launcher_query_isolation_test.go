//go:build wox_ui_smoke

package singlefile

import (
	"context"
	"fmt"
	"testing"
	"time"

	"wox/test/automationdriver"
	"wox/test/smoke"
	"wox/test/smokefixture"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Test005LauncherQueryIsolation drives a cooperative slow plugin through the real Node host.
func Test005LauncherQueryIsolation(t *testing.T) {
	writeSingleFilePlugin(t, "Wox.Plugin.SmokeSlow.js", slowNodePluginSource)
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		loadCtx, cancelLoad := context.WithTimeout(ctx, 12*time.Second)
		defer cancelLoad()
		waitForPluginResult(t, loadCtx, client, "phase2slow ", "Started 0, canceled 0")
		for attempt := 1; attempt <= 3; attempt++ {
			query := fmt.Sprintf("100+%d", attempt)
			title := fmt.Sprint(100 + attempt)
			if err := client.Perform(ctx, "launcher.query.input", woxui.AccessibilityActionSetValue, query); err != nil {
				t.Fatal(err)
			}
			if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
				input, hasInput := automationdriver.Find(snapshot, "launcher.query.input")
				results, hasResults := automationdriver.Find(snapshot, "launcher.results")
				_, showsCalculator := resultByLabel(snapshot, title)
				return hasInput && input.Value == query && hasResults && results.Value != "complete" && showsCalculator
			}); err != nil {
				t.Fatalf("calculator result was not visible while the slow plugin was running: %v", err)
			}
			if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
				input, hasInput := automationdriver.Find(snapshot, "launcher.query.input")
				results, hasResults := automationdriver.Find(snapshot, "launcher.results")
				return hasInput && input.Value == query && hasResults && results.Value == "complete"
			}); err != nil {
				t.Fatalf("global query did not finish after the slow plugin's deadline: %v", err)
			}
		}
		snapshot := smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "100+4")
		if _, found := resultByLabel(snapshot, "104"); !found {
			t.Fatal("calculator result missing while the third-party circuit is open")
		}
		// The fourth global query must skip the plugin. An explicit query can
		// still probe it and verify that every previous deadline reached Node.
		snapshot = smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "phase2slow ")
		if _, found := resultByLabel(snapshot, "Started 3, canceled 3"); !found {
			t.Fatalf("unexpected Node activity after the circuit opened: %+v", launcherResults(snapshot))
		}
		const query = "phase2slow wait"
		title := smoke.LocalizedText(t, ctx, client, "plugin_manager_query_timeout")
		if err := client.Perform(ctx, "launcher.query.input", woxui.AccessibilityActionSetValue, query); err != nil {
			t.Fatal(err)
		}
		// A targeted plugin has ten seconds to respond before Wox publishes the timeout result.
		if _, err := client.WaitForReasonWithTimeout(ctx, 20*time.Second, func(snapshot woxwidget.AutomationSnapshot) (bool, string) {
			input, _ := automationdriver.Find(snapshot, "launcher.query.input")
			results, _ := automationdriver.Find(snapshot, "launcher.results")
			_, found := resultByLabel(snapshot, title)
			return input.Value == query && results.Value == "complete" && found, fmt.Sprintf("results=%q, timeout result present=%t", results.Value, found)
		}); err != nil {
			t.Fatalf("wait for explicit plugin timeout: %v", err)
		}
	})
}

const slowNodePluginSource = `// {
//   "Id": "` + smokefixture.SlowNodePluginID + `",
//   "Name": "Single-file Slow Node Smoke",
//   "Version": "1.0.0",
//   "MinWoxVersion": "2.4.2",
//   "Runtime": "NODEJS",
//   "TriggerKeywords": ["*", "phase2slow"],
//   "SupportedOS": ["Windows", "Linux", "Macos"]
// }

let started = 0
let canceled = 0

module.exports.plugin = {
  async init() {},
  async query(ctx, query) {
    if ((query.IsGlobalQuery() && /^100\+\d+$/.test(query.RawQuery)) || query.RawQuery === "phase2slow wait") {
      started++
      await new Promise((_, reject) => {
        const onAbort = () => {
          canceled++
          reject(ctx.Signal.reason)
        }
        if (ctx.Signal.aborted) onAbort()
        else ctx.Signal.addEventListener("abort", onAbort, { once: true })
      })
    }
    if (query.IsGlobalQuery()) return { Results: [] }
    return { Results: [{ Title: "Started " + started + ", canceled " + canceled }] }
  }
}
`

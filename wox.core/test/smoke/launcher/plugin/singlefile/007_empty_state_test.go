//go:build wox_ui_smoke

package singlefile

import (
	"context"
	"testing"
	"wox/test/automationdriver"
	"wox/test/smoke"
)

// Test007LauncherSinglefileEmptyState verifies both SDK hosts through the rendered launcher.
// Flow: wait for each plugin to load -> return an empty response -> restore a normal result.
// Evidence: translated guidance has no selectable rows and disappears on the next hit.
func Test007LauncherSinglefileEmptyState(t *testing.T) {
	writeSingleFilePlugin(t, "Wox.Plugin.EmptyNode.js", `// {"Id":"com.wox.smoke.empty.node","Name":"Node Empty","Version":"1.0.0","MinWoxVersion":"2.4.2","Runtime":"NODEJS","TriggerKeywords":["sfemptyjs"],"SupportedOS":["Windows","Linux","Macos"],"I18n":{"en_US":{"empty_hint":"Add a bookmark"}}}
module.exports.plugin = {
  async init() {},
  async query(ctx, query) {
    if (query.Search) return { Results: [{ Title: "Node bookmark", Actions: [] }] }
    return { Results: [], EmptyState: { Title: "No bookmarks", SubTitle: "i18n:empty_hint" } }
  }
}
`)
	writeSingleFilePlugin(t, "Wox.Plugin.EmptyPython.py", `# {"Id":"com.wox.smoke.empty.python","Name":"Python Empty","Version":"1.0.0","MinWoxVersion":"2.4.2","Runtime":"PYTHON","TriggerKeywords":["sfemptypy"],"SupportedOS":["Windows","Linux","Macos"],"I18n":{"en_US":{"empty_hint":"Add a bookmark"}}}
from wox_plugin import QueryEmptyState, QueryResponse, Result, WoxImage
class Plugin:
    async def init(self, ctx, params):
        pass
    async def query(self, ctx, query):
        if query.search:
            return QueryResponse(results=[Result(title="Python bookmark", icon=WoxImage.new_emoji("📚"))])
        return QueryResponse(empty_state=QueryEmptyState("No bookmarks", "i18n:empty_hint"))
plugin = Plugin()
`)
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		for _, tc := range []struct{ trigger, hit string }{{"sfemptyjs ", "Node bookmark"}, {"sfemptypy ", "Python bookmark"}} {
			waitForPluginResult(t, ctx, client, tc.trigger+"ready", tc.hit)
			snap := smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, tc.trigger)
			msg, found := automationdriver.Find(snap, "launcher.results.message")
			if !found || msg.Label != "No bookmarks" || msg.Description != "Add a bookmark" || len(launcherResults(snap)) != 0 || msg.Selected {
				t.Fatalf("%s: missing or selectable empty state: %+v", tc.trigger, msg)
			}
			smoke.AssertNoDiagnostics(t, snap)
			snap = smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, tc.trigger+"hit")
			_, visible := automationdriver.Find(snap, "launcher.results.message")
			if _, hit := resultByLabel(snap, tc.hit); !hit || visible {
				t.Fatalf("%s: feedback did not yield to a result", tc.trigger)
			}
		}
	})
}

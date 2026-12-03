//go:build wox_ui_smoke

package clipboard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/i18n"
	"wox/test/automationdriver"
	"wox/test/smoke"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	woxclipboard "wox/util/clipboard"
)

// Test004LauncherPluginClipboardResultAction follows the launcher handoff into a Node plugin.
func Test004LauncherPluginClipboardResultAction(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.PreserveClipboard(t)
		smoke.ShowLauncher(t, ctx, client)
		userDir := os.Getenv(automationdriver.SharedUserDataDirectoryEnvironment)
		if userDir == "" {
			t.Fatal("missing smoke user directory")
		}
		pluginDir := filepath.Join(userDir, "plugins", "single-file")
		if err := os.MkdirAll(pluginDir, 0o755); err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(pluginDir, "ResultActionSmoke.js")
		if err := os.WriteFile(fixture, []byte(resultActionSmokeSource), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(fixture) })
		for {
			snapshot := smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "send-smoke ")
			if smoke.HasLauncherResultLabel(snapshot, "Result Action smoke ready") {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal("Result Action fixture never became ready")
			case <-time.After(250 * time.Millisecond):
			}
		}
		imagePath, width, height, expectedColor := createClipboardSmokeImage(t)
		injectClipboardSmokeImage(t, ctx, imagePath, expectedColor, width, height)
		dimensions := clipboardImageDimensions(width, height)
		runAction := func(key string) {
			t.Helper()
			labels := map[string]bool{key: true}
			for _, code := range []i18n.LangCode{i18n.LangCodeEnUs, i18n.LangCodeZhCn} {
				translations, err := i18n.GetI18nManager().GetLangMap(ctx, code)
				if err != nil {
					t.Fatal(err)
				}
				labels[translations[key]] = true
			}
			panel := smoke.OpenResultActionPanel(t, ctx, client)
			for _, node := range panel.Tree.Nodes {
				if strings.HasPrefix(node.AutomationID, "action-result-") && node.Role == woxui.AccessibilityRoleMenuItem && labels[node.Label] {
					if err := client.Perform(ctx, node.AutomationID, woxui.AccessibilityActionActivate, ""); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
			t.Fatalf("clipboard action %s was missing", key)
		}
		sendAndCheck := func(action, expected string) {
			t.Helper()
			runAction(action)
			if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
				input, found := automationdriver.Find(snapshot, "launcher.query.input")
				return found && input.Value == "send-smoke " && smoke.HasLauncherResultLabel(snapshot, expected)
			}); err != nil {
				t.Fatalf("wait for Result Action handoff in the ordinary query: %v", err)
			}
		}

		expectedImage := fmt.Sprintf("Original image %dx%d", width, height)
		waitForClipboardImageResult(t, ctx, client, dimensions)
		smoke.SelectLauncherResultDescriptionContains(t, ctx, client, dimensions)
		sendAndCheck("Inspect clipboard subject", expectedImage)
		waitForClipboardImageResult(t, ctx, client, dimensions)
		smoke.SelectLauncherResultDescriptionContains(t, ctx, client, dimensions)
		runAction("plugin_clipboard_mark_favorite")
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "cb fav ")
		smoke.SelectLauncherResultDescriptionContains(t, ctx, client, dimensions)
		sendAndCheck("Inspect clipboard subject", expectedImage)

		for _, tc := range []struct{ content, action, expected string }{
			{"Result Action 剪贴板文字", "Inspect clipboard subject", "Original text "},
			{"https://example.invalid/wox-result-action", "Inspect clipboard URL", "Original URL "},
		} {
			if err := woxclipboard.WriteText(tc.content); err != nil {
				t.Fatal(err)
			}
			for {
				snapshot := smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "cb ")
				if smoke.HasLauncherResultLabel(snapshot, tc.content) {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("copied text did not appear in Clipboard")
				case <-time.After(250 * time.Millisecond):
				}
			}
			smoke.SelectLauncherResultLabelPrefix(t, ctx, client, tc.content)
			sendAndCheck(tc.action, tc.expected+tc.content)
		}
	})
}

const resultActionSmokeSource = `// {
//   "Id": "6deef8d2-4b3f-4379-82ac-3290cffcbe86",
//   "Name": "Result Action Smoke",
//   "Version": "0.1.2",
//   "MinWoxVersion": "2.4.2",
//   "Runtime": "NODEJS",
//   "TriggerKeywords": ["send-smoke"],
//   "SupportedOS": ["Windows", "Linux", "Macos"]
// }
const fs = require("node:fs")
module.exports.plugin = {
  async init(ctx, {API}) {
    await API.RegisterResultAction(ctx, {
      Action: {Id: "inspect_url", Name: "Inspect clipboard URL", Matcher: {Types: ["url"], URLSchemes: ["https"]}, PreventHideAfterAction: true},
      Handler: (ctx, {Payload}) => API.ChangeQuery(ctx, {QueryType: "input", QueryText: "send-smoke ", ContextData: {title: "Original URL " + Payload.URL}})
    })
    await API.RegisterResultAction(ctx, {
      Action: {Id: "inspect", Name: "Inspect clipboard subject", Matcher: {Types: ["text", "image"]}, PreventHideAfterAction: true},
      Handler: async (ctx, {Payload}) => {
        let title = "Original text " + Payload.Text
        if (Payload.Type === "image") {
          const png = fs.readFileSync(Payload.Path)
          title = "Original image " + png.readUInt32BE(16) + "x" + png.readUInt32BE(20)
        }
        await API.ChangeQuery(ctx, {QueryType: "input", QueryText: "send-smoke ", ContextData: {title}})
      }
    })
  },
  async query(ctx, query) {
    return {Results: [{Title: query.ContextData?.title || "Result Action smoke ready", Icon: { ImageType: "emoji", ImageData: "🖼" }}]}
  }
}
`

//go:build wox_ui_smoke

package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"wox/test/automationdriver"
	"wox/test/smoke"
)

// Test011SettingUIRainTheme verifies that rain draws over a usable launcher.
// Flow: apply Wox Rain -> search -> open actions -> clear -> hide and reopen.
// Evidence: the live launcher presents both rain fields, accepts actions and completes a second query.
func Test011SettingUIRainTheme(t *testing.T) {
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		const rainID = "247d9305-6548-41cf-b387-229bcbb110c1"
		previous := persistedThemeID(t)
		openInstalledThemes(t, ctx, client)
		if previous != rainID {
			t.Cleanup(func() {
				cleanup, cancel := context.WithTimeout(context.Background(), smoke.CaseTimeout)
				defer cancel()
				openInstalledThemes(t, cleanup, client)
				if persistedThemeID(t) != previous {
					restorePreviousTheme(t, cleanup, client, previous)
				}
			})
			restorePreviousTheme(t, ctx, client, rainID)
		}
		if err := client.Hide(ctx); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, client)
		smoke.ReplaceLauncherQuery(t, ctx, client, "wox-smoke list-500 ")
		// A full results window exposes dozens of atlas cells even with reduced
		// motion. Require a fresh presented frame, independent of the caret blink.
		if err := client.ResetFrameMetrics(ctx); err != nil {
			t.Fatal(err)
		}
		if err := client.RequestFrame(ctx); err != nil {
			t.Fatal(err)
		}
		wait, cancel := context.WithTimeout(ctx, automationdriver.ActionTimeout)
		defer cancel()
		tick := time.NewTicker(25 * time.Millisecond)
		defer tick.Stop()
		draws := 0
		for draws < 24 {
			select {
			case <-wait.Done():
				t.Fatalf("expected a rain field in the presented results, got at most %d image draws", draws)
			case <-tick.C:
				metrics, err := client.FrameMetrics(ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range metrics.Recent {
					if s.Presented && s.HostCompleted {
						draws = max(draws, s.Work.ImageDraws)
					}
				}
			}
		}
		t.Logf("rain frame: %d image draws", draws)
		if dir := os.Getenv("WOX_SMOKE_ARTIFACT_DIR"); dir != "" {
			if err := client.Capture(ctx, filepath.Join(dir, "wox-rain.png")); err != nil {
				t.Fatal(err)
			}
		}
		smoke.OpenResultActionPanel(t, ctx, client)
		smoke.SetLauncherQueryAndWaitComplete(t, ctx, client, "")
		if err := client.Hide(ctx); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, client)
		smoke.ReplaceLauncherQuery(t, ctx, client, "wox-smoke quick-select ")
	})
}

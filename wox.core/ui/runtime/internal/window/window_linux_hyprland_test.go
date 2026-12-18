//go:build linux

package window

import (
	"errors"
	"strings"
	"testing"

	"wox/util"
)

func TestHyprlandLayerNoAnimScriptMatchesDesktopID(t *testing.T) {
	script := hyprlandLayerNoAnimScript(util.LinuxDesktopAppID)
	if got := hyprlandClassPattern(util.LinuxDesktopAppID, util.LinuxDesktopWMClass); got != `^(io\.github\.WoxLauncher\.Wox|wox)$` {
		t.Fatalf("class pattern = %q", got)
	}
	for _, want := range []string{
		`if wox_layer_no_anim == nil then`,
		`namespace = [[^io\.github\.WoxLauncher\.Wox$]]`,
		`name = "wox-no-layer-anim"`,
		`no_anim = true`,
		`name = "wox-no-border"`,
		`border_size = 0, no_shadow = true`,
		`if wox_no_hyprbars == nil and hl.plugin ~= nil and hl.plugin.hyprbars ~= nil then`,
		`name = "wox-no-hyprbars"`,
		`["hyprbars:no_bar"] = true`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q:\n%s", want, script)
		}
	}
}

func TestHyprlandLayerNoAnimInstallsOnceAndRetriesAfterFailure(t *testing.T) {
	hyprlandLayerRule.mu.Lock()
	hyprlandLayerRule.ready = false
	hyprlandLayerRule.mu.Unlock()
	t.Cleanup(func() {
		hyprlandLayerRule.mu.Lock()
		hyprlandLayerRule.ready = false
		hyprlandLayerRule.mu.Unlock()
	})

	var calls int
	if err := ensureHyprlandLayerNoAnimWith(func(string) error {
		calls++
		return errors.New("hyprctl unavailable")
	}); err == nil {
		t.Fatal("install error was dropped")
	}
	if err := ensureHyprlandLayerNoAnimWith(func(script string) error {
		calls++
		if !strings.Contains(script, "no_anim = true") {
			t.Fatalf("script = %s", script)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ensureHyprlandLayerNoAnimWith(func(string) error {
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("hyprctl calls = %d, want 2", calls)
	}
}

func TestHyprlandLayerNoAnimRestoresAfterConfigReload(t *testing.T) {
	hyprlandLayerRule.mu.Lock()
	hyprlandLayerRule.ready = true
	hyprlandLayerRule.mu.Unlock()
	t.Cleanup(func() {
		hyprlandLayerRule.mu.Lock()
		hyprlandLayerRule.ready = false
		hyprlandLayerRule.mu.Unlock()
	})

	var calls int
	if err := restoreHyprlandLayerNoAnim(func(script string) error {
		calls++
		if !strings.Contains(script, "no_anim = true") {
			t.Fatalf("script = %s", script)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ensureHyprlandLayerNoAnimWith(func(string) error {
		calls++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("hyprctl calls = %d, want 1", calls)
	}
}

func TestHyprlandConfigReloadedEvent(t *testing.T) {
	if !hyprlandConfigReloaded("configreloaded>>\n") || !hyprlandConfigReloaded("  configreloaded>>done") {
		t.Fatal("config reload event was not recognized")
	}
	if hyprlandConfigReloaded("openwindow>>configreloaded") || hyprlandConfigReloaded("configreloaded") {
		t.Fatal("unrelated event looked like a config reload")
	}
}

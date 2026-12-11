package launcher

import (
	"runtime"
	"strings"

	"wox/setting"
	woxui "wox/ui/runtime"
)

type navigationBindingConfig struct {
	mode  setting.NavigationBindingMode
	up    string
	down  string
	left  string
	right string
}

type navigationBindingEntry struct {
	hotkey   string
	labelKey string
}

func navigationBindingConfigFromSettings(data settingsData) navigationBindingConfig {
	return navigationBindingConfig{
		mode:  data.NavigationBindings,
		up:    data.NavigationUpHotkey,
		down:  data.NavigationDownHotkey,
		left:  data.NavigationLeftHotkey,
		right: data.NavigationRightHotkey,
	}
}

// navigationDirection resolves the configured result navigation shortcuts.
func navigationDirection(config navigationBindingConfig, event woxui.KeyEvent) woxui.Key {
	return navigationDirectionForPlatform(config, event, runtime.GOOS)
}

func navigationDirectionForPlatform(config navigationBindingConfig, event woxui.KeyEvent, platform string) woxui.Key {
	if !event.Down || event.Composing {
		return ""
	}
	if config.mode == setting.NavigationBindingModeCustom {
		switch {
		case hotkeyMatches(config.up, event):
			return woxui.KeyArrowUp
		case hotkeyMatches(config.down, event):
			return woxui.KeyArrowDown
		case hotkeyMatches(config.left, event):
			return woxui.KeyArrowLeft
		case hotkeyMatches(config.right, event):
			return woxui.KeyArrowRight
		default:
			return ""
		}
	}
	modifier := woxui.KeyModifierAlt
	if platform == "darwin" {
		modifier = woxui.KeyModifierControl
	}
	if event.Modifiers != modifier {
		return ""
	}
	switch config.mode {
	case setting.NavigationBindingModeEmacs:
		switch event.Key {
		case "p":
			return woxui.KeyArrowUp
		case "n":
			return woxui.KeyArrowDown
		case "b":
			return woxui.KeyArrowLeft
		case "f":
			return woxui.KeyArrowRight
		}
	case setting.NavigationBindingModeVim:
		switch event.Key {
		case "k":
			return woxui.KeyArrowUp
		case "j":
			return woxui.KeyArrowDown
		case "h":
			return woxui.KeyArrowLeft
		case "l":
			return woxui.KeyArrowRight
		}
	}
	return ""
}

// activeNavigationBindings returns the active directional shortcuts for display in Hotkey Overview.
func activeNavigationBindings(config navigationBindingConfig, platform string) []navigationBindingEntry {
	modifier := "alt+"
	if platform == "darwin" {
		modifier = "ctrl+"
	}
	switch config.mode {
	case setting.NavigationBindingModeEmacs:
		return []navigationBindingEntry{
			{modifier + "p", "i18n:ui_navigation_up_hotkey"},
			{modifier + "n", "i18n:ui_navigation_down_hotkey"},
			{modifier + "b", "i18n:ui_navigation_left_hotkey"},
			{modifier + "f", "i18n:ui_navigation_right_hotkey"},
		}
	case setting.NavigationBindingModeVim:
		return []navigationBindingEntry{
			{modifier + "k", "i18n:ui_navigation_up_hotkey"},
			{modifier + "j", "i18n:ui_navigation_down_hotkey"},
			{modifier + "h", "i18n:ui_navigation_left_hotkey"},
			{modifier + "l", "i18n:ui_navigation_right_hotkey"},
		}
	case setting.NavigationBindingModeCustom:
		candidates := []navigationBindingEntry{
			{strings.TrimSpace(config.up), "i18n:ui_navigation_up_hotkey"},
			{strings.TrimSpace(config.down), "i18n:ui_navigation_down_hotkey"},
			{strings.TrimSpace(config.left), "i18n:ui_navigation_left_hotkey"},
			{strings.TrimSpace(config.right), "i18n:ui_navigation_right_hotkey"},
		}
		entries := make([]navigationBindingEntry, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.hotkey != "" {
				entries = append(entries, candidate)
			}
		}
		return entries
	default:
		return nil
	}
}

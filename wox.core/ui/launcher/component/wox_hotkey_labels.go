package component

import (
	"runtime"
	"slices"
	"strings"
)

// platformKeycapLabel takes a formatted key name. Keep side-specific modifiers and
// numpad keys spelled out so they remain distinguishable from ordinary keys.
func platformKeycapLabel(label string) string {
	if runtime.GOOS != "darwin" {
		return label
	}
	switch label {
	case "Cmd":
		return "⌘"
	case "Ctrl":
		return "⌃"
	case "Option":
		return "⌥"
	case "Shift":
		return "⇧"
	case "Enter":
		return "↵"
	case "Esc":
		return "⎋"
	case "Tab":
		return "⇥"
	case "Backspace":
		return "⌫"
	case "Delete":
		return "⌦"
	case "Up":
		return "↑"
	case "Down":
		return "↓"
	case "Left":
		return "←"
	case "Right":
		return "→"
	default:
		return label
	}
}

// HotkeyDisplayText is the compact text fallback for a chord that cannot fit as separate keycaps.
func HotkeyDisplayText(labels []string) string {
	if runtime.GOOS != "darwin" {
		return strings.Join(labels, " + ")
	}
	display := make([]string, len(labels))
	for i, label := range labels {
		display[i] = platformKeycapLabel(label)
	}
	return strings.Join(display, " ")
}

// KeycapText returns the displayed chord in binding order for matching searches by symbol.
func KeycapText(labels []string) string {
	var chord strings.Builder
	for _, label := range labels {
		chord.WriteString(platformKeycapLabel(label))
	}
	return chord.String()
}

// InlineHotkeyLabel keeps the spoken shortcut intact while presenting a compact Mac chord.
func InlineHotkeyLabel(shortcut string) string {
	if runtime.GOOS != "darwin" || shortcut == "" {
		return shortcut
	}
	keys := FormatHotkeyLabels(shortcut)
	if len(keys) == 0 {
		return shortcut
	}
	var chord []string
	for _, modifier := range []string{"Ctrl", "Option", "Shift", "Cmd"} {
		if slices.Contains(keys[:len(keys)-1], modifier) {
			chord = append(chord, platformKeycapLabel(modifier))
		}
	}
	// Keep side-specific modifiers and multi-word keys readable.
	last := platformKeycapLabel(keys[len(keys)-1])
	if strings.Contains(last, " ") || len(chord) != len(keys)-1 {
		return shortcut
	}
	return strings.Join(chord, "") + last
}

// FormatHotkeyLabels applies platform labels while keeping each physical key separate.
func FormatHotkeyLabels(hotkey string) []string {
	hotkey = strings.TrimSpace(hotkey)
	hotkey = strings.TrimPrefix(hotkey, "hold:")
	parts := strings.Split(strings.TrimSpace(hotkey), "+")
	labels := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		switch strings.ToLower(part) {
		case "cmd", "command", "meta", "super", "win", "window":
			if runtime.GOOS == "darwin" {
				part = "Cmd"
			} else if runtime.GOOS == "windows" {
				part = "Win"
			} else {
				part = "Super"
			}
		case "ctrl", "control":
			part = "Ctrl"
		case "alt", "option":
			if runtime.GOOS == "darwin" {
				part = "Option"
			} else {
				part = "Alt"
			}
		case "shift":
			part = "Shift"
		case "capslock", "caps_lock", "caps lock":
			part = "Caps Lock"
		case "left_ctrl":
			part = "Left Ctrl"
		case "right_ctrl":
			part = "Right Ctrl"
		case "left_shift":
			part = "Left Shift"
		case "right_shift":
			part = "Right Shift"
		case "left_alt":
			if runtime.GOOS == "darwin" {
				part = "Left Option"
			} else {
				part = "Left Alt"
			}
		case "right_alt":
			if runtime.GOOS == "darwin" {
				part = "Right Option"
			} else {
				part = "Right Alt"
			}
		case "left_cmd", "left_win":
			if runtime.GOOS == "darwin" {
				part = "Left Cmd"
			} else if runtime.GOOS == "windows" {
				part = "Left Win"
			} else {
				part = "Left Super"
			}
		case "right_cmd", "right_win":
			if runtime.GOOS == "darwin" {
				part = "Right Cmd"
			} else if runtime.GOOS == "windows" {
				part = "Right Win"
			} else {
				part = "Right Super"
			}
		case "enter", "return":
			part = "Enter"
		case "space":
			part = "Space"
		case "escape", "esc":
			part = "Esc"
		case "backspace":
			part = "Backspace"
		case "delete", "del":
			part = "Delete"
		case "tab":
			part = "Tab"
		case "backquote", "tilde":
			part = "~"
		case "arrowup", "up":
			part = "Up"
		case "arrowdown", "down":
			part = "Down"
		case "arrowleft", "left":
			part = "Left"
		case "arrowright", "right":
			part = "Right"
		case "pageup":
			part = "PageUp"
		case "pagedown":
			part = "PageDown"
		case "home":
			part = "Home"
		case "end":
			part = "End"
		case "insert":
			part = "Insert"
		case "numlock":
			part = "NumLock"
		case "scrolllock":
			part = "ScrollLock"
		case "pause":
			part = "Pause"
		case "printscreen":
			part = "PrintScreen"
		case "numpad0", "numpad1", "numpad2", "numpad3", "numpad4", "numpad5", "numpad6", "numpad7", "numpad8", "numpad9":
			part = "Numpad " + part[len("numpad"):]
		default:
			if len([]rune(part)) == 1 {
				part = strings.ToUpper(part)
			}
		}
		if part != "" {
			labels = append(labels, part)
		}
	}
	return labels
}

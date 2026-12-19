package ui

import (
	"github.com/stretchr/testify/require"
	"testing"
	"wox/plugin"
	"wox/setting"
)

// An unavailable combination must not be offered or consume a suggestion slot.
func TestQueryShortcutLetters(t *testing.T) {
	items := []plugin.QueryHotkeyRecommendation{
		{Query: "f "}, {Query: "cb fav ", Entrance: setting.QueryEntrance{Command: "fav"}}, {Query: "v "}, {Query: "123 "},
	}
	got := assignShortcutLetters(items, func(combo string) bool { return combo != "Ctrl+Alt+A" })
	require.Len(t, got, 2)
	require.Equal(t, "Ctrl+Alt+F", got[0].Hotkey)
	require.Equal(t, "Ctrl+Alt+V", got[1].Hotkey)
}

// Avoid probing system shortcuts that cannot be shown.
func TestQueryShortcutProbeLimit(t *testing.T) {
	var probes []string
	got := assignShortcutLetters([]plugin.QueryHotkeyRecommendation{{Query: "a "}, {Query: "b "}, {Query: "c "}, {Query: "d "}, {Query: "e "}}, func(combo string) bool {
		probes = append(probes, combo)
		return combo != "Ctrl+Alt+B"
	})
	require.Len(t, got, 3)
	require.Equal(t, []string{"Ctrl+Alt+A", "Ctrl+Alt+B", "Ctrl+Alt+C", "Ctrl+Alt+D"}, probes)
}

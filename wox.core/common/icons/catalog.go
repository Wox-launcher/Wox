package icons

import (
	"fmt"
	"sort"
	"sync/atomic"

	"wox/common"
)

var currentTheme atomic.Value

func init() {
	currentTheme.Store(DefaultTheme())
}

// Get returns the current theme's icon, falling back to the default pack.
func Get(name string) common.WoxImage {
	if theme, ok := currentTheme.Load().(Theme); ok && theme != nil {
		if icon, found := theme.Icon(name); found {
			return icon
		}
	}
	if icon, found := DefaultTheme().Icon(name); found {
		return icon
	}
	return common.WoxImage{}
}

// MustGet is Get for call sites that treat a missing catalog name as a programming error.
func MustGet(name string) common.WoxImage {
	icon := Get(name)
	if icon.IsEmpty() {
		panic("unknown icon: " + name)
	}
	return icon
}

// SetTheme replaces the process-wide icon pack. Missing names keep using default.
func SetTheme(theme Theme) {
	if theme == nil {
		theme = DefaultTheme()
	}
	currentTheme.Store(theme)
}

// CurrentTheme returns the active icon pack.
func CurrentTheme() Theme {
	if theme, ok := currentTheme.Load().(Theme); ok && theme != nil {
		return theme
	}
	return DefaultTheme()
}

var defaultTheme Theme

// DefaultTheme returns the built-in Wox icon pack.
func DefaultTheme() Theme {
	if defaultTheme == nil {
		defaultTheme = NewMapTheme("default", defaultIcons())
	}
	return defaultTheme
}

func defaultIcons() map[string]common.WoxImage {
	icons := make(map[string]common.WoxImage, len(defaultUIIcons)+len(defaultPluginIcons)+len(defaultActionIcons)+len(defaultSysIcons)+len(defaultMiscIcons)+len(defaultWindowIcons)+len(symbolPaths)+100)
	for name, icon := range defaultUIIcons {
		icons[name] = icon
	}
	for name, icon := range defaultPluginIcons {
		icons[name] = icon
	}
	for name, icon := range defaultActionIcons {
		icons[name] = icon
	}
	for name, icon := range defaultSysIcons {
		icons[name] = icon
	}
	for name, icon := range defaultMiscIcons {
		icons[name] = icon
	}
	for name, icon := range defaultWindowIcons {
		icons[name] = icon
	}
	for name, paths := range symbolPaths {
		icons[name] = newActionIcon(paths)
	}
	// Use outlines instead of SVG text so numbered icons work without a font.
	for i := range 100 {
		icons[fmt.Sprintf("symbol.number-%02d", i)] = newActionIcon(`<path d="` + digitPaths[i/10] + `"/><path transform="translate(10 0)" d="` + digitPaths[i%10] + `"/>`)
	}
	return icons
}

var digitPaths = [...]string{
	"M7 5q-3 0-3 4v6q0 4 3 4t3-4V9q0-4-3-4z",
	"M4 8l3-3v14M4 19h6",
	"M4 8a3 3 0 0 1 6 0v1q0 2-3 5l-3 4v1h6",
	"M4 7q1-2 3-2a3 3 0 0 1 3 3q0 4-4 4 4 0 4 4a3 3 0 0 1-3 3q-2 0-3-2",
	"M9 19V5L3 15h8",
	"M10 5H4v6h3q3 0 3 4t-3 4q-2 0-3-2",
	"M9 5q-5 2-5 9v2a3 3 0 0 0 6 0v-2a3 3 0 0 0-6 0",
	"M4 5h6L5 19",
	"M7 12a3 3.5 0 1 1 0-7 3 3.5 0 1 1 0 7 3 3.5 0 1 1 0 7 3 3.5 0 1 1 0-7",
	"M5 19q5-2 5-9V8a3 3 0 0 0-6 0v2a3 3 0 0 0 6 0",
}

// Names returns every semantic name registered by the default theme.
func Names() []string {
	icons := defaultIcons()
	names := make([]string, 0, len(icons))
	for name := range icons {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

package overlay

import (
	"encoding/hex"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"wox/common"
	woxui "wox/ui/runtime"
)

var (
	themeMu       sync.Mutex
	themeProvider func() common.Theme
)

// SetThemeProvider registers the Wox theme source used by overlays that paint
// AppBackgroundColor over native window material.
func SetThemeProvider(provider func() common.Theme) {
	themeMu.Lock()
	themeProvider = provider
	themeMu.Unlock()
}

// CurrentTheme returns the active theme or the default overlay fallbacks.
func CurrentTheme() common.Theme {
	themeMu.Lock()
	provider := themeProvider
	themeMu.Unlock()
	if provider == nil {
		return common.Theme{}
	}
	return provider()
}

// ChromeColors carries the resolved overlay colors and their fallbacks across
// processes. Marshaling common.Theme would send the authored launcher artwork
// and make each helper compile it before showing its first window.
type ChromeColors struct {
	AppBackgroundColor, OverlayBackgroundColor              string
	OverlayFontColor, ActionItemFontColor, ToolbarFontColor string
}

// ChromeColorsFromTheme keeps the inputs to ThemeBackground and CurrentThemeChrome.
func ChromeColorsFromTheme(theme common.Theme) ChromeColors {
	return ChromeColors{
		AppBackgroundColor: theme.AppBackgroundColor, OverlayBackgroundColor: theme.OverlayBackgroundColor,
		OverlayFontColor: theme.OverlayFontColor, ActionItemFontColor: theme.ActionItemFontColor, ToolbarFontColor: theme.ToolbarFontColor,
	}
}

// Theme supplies a helper's local overlay provider without decoding a theme document.
func (colors ChromeColors) Theme() common.Theme {
	return common.Theme{
		AppBackgroundColor: colors.AppBackgroundColor, OverlayBackgroundColor: colors.OverlayBackgroundColor,
		OverlayFontColor: colors.OverlayFontColor, ActionItemFontColor: colors.ActionItemFontColor, ToolbarFontColor: colors.ToolbarFontColor,
	}
}

// ThemeChrome is the window wash and readable text color shared by overlays.
type ThemeChrome struct {
	Background woxui.Color
	Foreground woxui.Color
	Light      bool
}

// ThemeControlColors are the extra colors native controls need on an overlay. They come from
// the plugin palette so native controls match plugin HTML that uses the theme color API.
type ThemeControlColors struct {
	Success, Warning, WarningText, Error woxui.Color
	Hover                                woxui.Color
	Disabled                             woxui.Color
	Link                                 woxui.Color
	Focus                                woxui.Color
	SelectedText                         woxui.Color
	Secondary                            woxui.Color
	Border                               woxui.Color
	Accent                               woxui.Color
	AccentText                           woxui.Color
	Selection                            woxui.Color
}

// CurrentThemeControlColors resolves control colors for the active theme. It is separate from
// CurrentThemeChrome because resolving the palette costs more than the chrome-only callers need.
func CurrentThemeControlColors(chrome ThemeChrome) ThemeControlColors {
	themeMu.Lock()
	provider := themeProvider
	themeMu.Unlock()
	theme := common.Theme{}
	if provider != nil {
		theme = provider()
	}
	palette := theme.PluginColors()
	status := theme.StatusColors(!chrome.Light)
	accent, accentText := resolveControlAccent(theme, palette, chrome)
	secondary := parseThemeCSSColor(palette.SecondaryText, chrome.Foreground)
	hover := chrome.Foreground
	hover.A = 20
	return ThemeControlColors{
		Success: woxui.Color(status.Success), Warning: woxui.Color(status.Warning), WarningText: woxui.Color(status.WarningText), Error: woxui.Color(status.Error),
		Hover: parseThemeCSSColor(theme.ResolvedColors()["ResultItemHoverBackgroundColor"], hover), Disabled: secondary, Link: accent,
		Focus: parseThemeCSSColor(theme.QueryBoxCursorColor, accent), SelectedText: parseThemeCSSColor(theme.ResultItemActiveTitleColor, chrome.Foreground),
		Secondary: parseThemeCSSColor(palette.SecondaryText, chrome.Foreground), Border: parseThemeCSSColor(palette.Border, chrome.Foreground),
		Accent: accent, AccentText: accentText,
		Selection: parseThemeCSSColor(palette.Selection, chrome.Foreground),
	}
}

// resolveControlAccent ensures interactive controls (checkboxes, switches, primary buttons)
// keep >= 3:1 contrast against the overlay surface. Themes like Glass, Jade, and Dark use
// translucent or low-contrast ResultItemActiveBackgroundColor fills that disappear on controls.
func resolveControlAccent(theme common.Theme, palette common.ThemePluginColors, chrome ThemeChrome) (woxui.Color, woxui.Color) {
	backdrop := woxui.Color{R: 0xF5, G: 0xF5, B: 0xF5, A: 255}
	if !chrome.Light {
		backdrop = woxui.Color{R: 0x12, G: 0x12, B: 0x14, A: 255}
	}
	surface := opaqueOver(chrome.Background, backdrop)

	accent := parseThemeCSSColor(palette.Accent, chrome.Foreground)
	keptPalette := contrastRatio(accent, surface) >= 3.0
	if !keptPalette {
		resolved := false
		for _, raw := range []string{theme.ResolvedColors()["BaseAccentColor"], theme.ResultItemActiveIndicatorColor, theme.QueryBoxCursorColor} {
			parsed := parseThemeCSSColor(raw, woxui.Color{})
			if parsed.A == 0 {
				continue
			}
			candidate := opaqueOver(parsed, surface)
			if contrastRatio(candidate, surface) >= 3.0 {
				accent = candidate
				resolved = true
				break
			}
		}
		if !resolved {
			accent = opaqueOver(chrome.Foreground, surface)
		}
	}

	if keptPalette {
		paletteText := parseThemeCSSColor(palette.AccentText, chrome.Background)
		if contrastRatio(paletteText, accent) >= 4.5 {
			return accent, paletteText
		}
	}
	candidates := []woxui.Color{
		opaqueOver(chrome.Background, backdrop),
		opaqueOver(chrome.Foreground, backdrop),
		{R: 255, G: 255, B: 255, A: 255},
		{R: 0x16, G: 0x16, B: 0x1A, A: 255},
	}
	bestText := candidates[0]
	bestRatio := contrastRatio(bestText, accent)
	for _, cand := range candidates[1:] {
		if r := contrastRatio(cand, accent); r > bestRatio {
			bestText = cand
			bestRatio = r
		}
	}
	return accent, bestText
}

func opaqueOver(fg, bg woxui.Color) woxui.Color {
	if fg.A == 255 {
		return fg
	}
	alpha := float64(fg.A) / 255
	return woxui.Color{
		R: uint8(math.Round(float64(fg.R)*alpha + float64(bg.R)*(1-alpha))),
		G: uint8(math.Round(float64(fg.G)*alpha + float64(bg.G)*(1-alpha))),
		B: uint8(math.Round(float64(fg.B)*alpha + float64(bg.B)*(1-alpha))),
		A: 255,
	}
}

func relativeLuminance(c woxui.Color) float64 {
	linear := func(channel uint8) float64 {
		v := float64(channel) / 255.0
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

// MonochromeForeground picks black or white for the higher contrast against an opaque fill.
func MonochromeForeground(background woxui.Color) woxui.Color {
	black := woxui.Color{A: 255}
	white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	if contrastRatio(white, background) > contrastRatio(black, background) {
		return white
	}
	return black
}

func contrastRatio(a, b woxui.Color) float64 {
	l1 := relativeLuminance(a)
	l2 := relativeLuminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

var (
	themeFallbackBackground = woxui.Color{R: 24, G: 29, B: 38, A: 242}
	themeFallbackDarkText   = woxui.Color{R: 246, G: 246, B: 246, A: 255}
	themeFallbackLightText  = woxui.Color{R: 28, G: 28, B: 30, A: 255}
)

// ThemeBackground is the painted wash for floating overlay windows.
// OverlayBackgroundColor wins so a transparent launcher frame does not leave
// the overlay sitting on the desktop. Otherwise it keeps AppBackgroundColor.
func ThemeBackground(fallback woxui.Color) woxui.Color {
	themeMu.Lock()
	provider := themeProvider
	themeMu.Unlock()
	if provider == nil {
		return fallback
	}
	theme := provider()
	return parseThemeCSSColor(theme.OverlayBackgroundColor, parseThemeCSSColor(theme.AppBackgroundColor, fallback))
}

// CurrentThemeChrome resolves the overlay fill and a matching foreground.
// Text follows OverlayFontColor, then action-item text, then toolbar text.
func CurrentThemeChrome() ThemeChrome {
	background := ThemeBackground(themeFallbackBackground)
	fallbackText := themeFallbackDarkText
	if !ColorIsDark(background) {
		fallbackText = themeFallbackLightText
	}
	foreground := fallbackText
	themeMu.Lock()
	provider := themeProvider
	themeMu.Unlock()
	if provider != nil {
		theme := provider()
		foreground = parseThemeCSSColor(theme.OverlayFontColor, parseThemeCSSColor(theme.ActionItemFontColor, parseThemeCSSColor(theme.ToolbarFontColor, fallbackText)))
	}
	light := !ColorIsDark(background)
	return ThemeChrome{Background: SurfaceFill(runtime.GOOS, background, light), Foreground: foreground, Light: light}
}

// ApplyThemeAppearance makes an overlay follow the current Wox light/dark material.
func ApplyThemeAppearance(options *WindowOptions) {
	if options == nil {
		return
	}
	options.LightAppearance = CurrentThemeChrome().Light
	options.FollowsThemeAppearance = true
}

// ColorIsDark reports whether a fill should request the dark window appearance.
func ColorIsDark(color woxui.Color) bool {
	linear := func(value uint8) float64 {
		channel := float64(value) / 255
		if channel <= 0.03928 {
			return channel / 12.92
		}
		return math.Pow((channel+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(color.R)+0.7152*linear(color.G)+0.0722*linear(color.B) < 0.5
}

func parseThemeCSSColor(value string, fallback woxui.Color) woxui.Color {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") {
		raw := strings.TrimPrefix(value, "#")
		if len(raw) == 6 || len(raw) == 8 {
			decoded, err := hex.DecodeString(raw)
			if err == nil {
				color := woxui.Color{R: decoded[0], G: decoded[1], B: decoded[2], A: 255}
				if len(decoded) == 4 {
					color.A = decoded[3]
				}
				return color
			}
		}
	}
	if (strings.HasPrefix(value, "rgb(") || strings.HasPrefix(value, "rgba(")) && strings.HasSuffix(value, ")") {
		start := strings.IndexByte(value, '(')
		parts := strings.Split(value[start+1:len(value)-1], ",")
		if len(parts) == 3 || len(parts) == 4 {
			channels := make([]float64, len(parts))
			valid := true
			for index, part := range parts {
				channel, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
				if err != nil {
					valid = false
					break
				}
				channels[index] = channel
			}
			if valid {
				alpha := float64(255)
				if len(channels) == 4 {
					alpha = channels[3]
					if alpha <= 1 {
						alpha = math.Floor(alpha * 255)
					}
				}
				return woxui.Color{
					R: themeColorByte(channels[0]),
					G: themeColorByte(channels[1]),
					B: themeColorByte(channels[2]),
					A: themeColorByte(alpha),
				}
			}
		}
	}
	return fallback
}

func themeColorByte(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(value)
}

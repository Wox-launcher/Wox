package edition2026

import (
	"strconv"
	"strings"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
)

var (
	colorCanvas       = woxui.Color{R: 22, G: 22, B: 26, A: 255}    // #16161A
	colorSurface      = woxui.Color{R: 30, G: 30, B: 36, A: 255}    // #1E1E24
	colorTextPrimary  = woxui.Color{R: 245, G: 245, B: 247, A: 255} // #F5F5F7
	colorTextMuted    = woxui.Color{R: 168, G: 168, B: 179, A: 255} // #A8A8B3
	colorAmber        = woxui.Color{R: 242, G: 166, B: 90, A: 255}  // #F2A65A
	colorHairline     = woxui.Color{R: 255, G: 255, B: 255, A: 30}  // ~12% white
	colorHover        = woxui.Color{R: 255, G: 255, B: 255, A: 18}
	colorTrackBg      = woxui.Color{R: 255, G: 255, B: 255, A: 18}
	colorSoftTint     = woxui.Color{R: 255, G: 255, B: 255, A: 6}
	colorControlFill  = woxui.Color{R: 245, G: 245, B: 247, A: 255}
	colorControlLabel = woxui.Color{R: 22, G: 22, B: 26, A: 255}
)

func editionControlTheme() woxcomponent.ControlTheme {
	return woxcomponent.ControlTheme{
		Dark:                    true,
		Background:              colorCanvas,
		Surface:                 colorSurface,
		Text:                    colorTextPrimary,
		TextSecondary:           colorTextMuted,
		BodyText:                colorTextPrimary,
		ControlText:             colorTextPrimary,
		ChromeText:              colorTextMuted,
		Disabled:                colorTextMuted,
		Border:                  colorHairline,
		Hover:                   colorHover,
		InputBackground:         woxui.Color{R: 255, G: 255, B: 255, A: 8},
		InputText:               colorTextPrimary,
		Focus:                   colorAmber,
		TextSelectionBackground: woxui.Color{R: 242, G: 166, B: 90, A: 72},
		TextSelectionText:       colorTextPrimary,
		Accent:                  colorTextPrimary,
		AccentText:              colorCanvas,
	}
}

func colorWithAlpha(c woxui.Color, alpha uint8) woxui.Color {
	c.A = alpha
	return c
}

func lerpColor(a, b woxui.Color, t float32) woxui.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return woxui.Color{
		R: uint8(float32(a.R) + (float32(b.R)-float32(a.R))*t),
		G: uint8(float32(a.G) + (float32(b.G)-float32(a.G))*t),
		B: uint8(float32(a.B) + (float32(b.B)-float32(a.B))*t),
		A: uint8(float32(a.A) + (float32(b.A)-float32(a.A))*t),
	}
}

func parseHexColor(hex string, fallback woxui.Color) woxui.Color {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 && len(s) != 8 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	if len(s) == 6 {
		return woxui.Color{
			R: uint8((v >> 16) & 0xFF),
			G: uint8((v >> 8) & 0xFF),
			B: uint8(v & 0xFF),
			A: 255,
		}
	}
	return woxui.Color{
		R: uint8((v >> 24) & 0xFF),
		G: uint8((v >> 16) & 0xFF),
		B: uint8((v >> 8) & 0xFF),
		A: uint8(v & 0xFF),
	}
}

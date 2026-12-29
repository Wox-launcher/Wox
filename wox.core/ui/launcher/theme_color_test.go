package launcher

import (
	"testing"

	"wox/common"
	woxui "wox/ui/runtime"
)

func TestPaletteStatusColors(t *testing.T) {
	for _, tc := range []struct{ background, success, errorColor, warning, warningText string }{
		{"#111111", "", "", "", ""}, {"#ffffff", "", "", "", ""}, {"#111111", "#123456", "#abcdef", "#345678", "#56789a"},
	} {
		input := common.Theme{AppBackgroundColor: tc.background, SuccessColor: tc.success, ErrorColor: tc.errorColor, WarningColor: tc.warning, WarningTextColor: tc.warningText}
		palette := paletteForTheme(fromCoreTheme(input))
		got := palette.componentTheme().Controls
		want := input.StatusColors(palette.isDark())
		if got.Success != woxui.Color(want.Success) || got.Error != woxui.Color(want.Error) || got.Warning != woxui.Color(want.Warning) || got.WarningText != woxui.Color(want.WarningText) {
			t.Errorf("background %s: got success %#v, error %#v, warning %#v, warning text %#v; want %#v", tc.background, got.Success, got.Error, got.Warning, got.WarningText, want)
		}
	}
}

func TestThemeColorHSVRoundTripAndCSSEncoding(t *testing.T) {
	parsed, ok := decodeThemeColor("rgba(22, 22, 26, 0.52)")
	if !ok || parsed.A != 132 {
		t.Fatalf("parsed Flutter CSS alpha = %#v, %t, want alpha 132", parsed, ok)
	}
	original := woxui.Color{R: 22, G: 22, B: 26, A: 132}
	roundTrip := themeColorFromHSV(themeColorToHSV(original))
	if roundTrip != original {
		t.Fatalf("HSV round trip = %#v, want %#v", roundTrip, original)
	}
	if encoded := encodeThemeColor(roundTrip); encoded != "#16161A84" {
		t.Fatalf("encoded color = %q, want #16161A84", encoded)
	}
}

func TestPaletteMapsResultTailIndependentlyFromSubtitle(t *testing.T) {
	theme := paletteForTheme(themeData{
		ResultItemSubTitleColor:       "#0A141E",
		ResultItemTailTextColor:       "#C85028",
		ResultItemActiveTailTextColor: "#28B45A",
	}).componentTheme()
	if theme.ResultTail != (woxui.Color{R: 0xC8, G: 0x50, B: 0x28, A: 255}) {
		t.Fatalf("result tail = %#v, want the dedicated tail token", theme.ResultTail)
	}
	if theme.SelectedTail != (woxui.Color{R: 0x28, G: 0xB4, B: 0x5A, A: 255}) {
		t.Fatalf("selected tail = %#v, want the dedicated active tail token", theme.SelectedTail)
	}
	if theme.ResultSubtitle == theme.ResultTail {
		t.Fatalf("result tail reused subtitle color %#v", theme.ResultSubtitle)
	}
}

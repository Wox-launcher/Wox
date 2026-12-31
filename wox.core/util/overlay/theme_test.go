package overlay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"wox/common"
	woxui "wox/ui/runtime"
)

// Saturated green and blue have very different luminance despite equal peak channels.
func TestMonochromeForeground(t *testing.T) {
	black := woxui.Color{A: 255}
	white := woxui.Color{R: 255, G: 255, B: 255, A: 255}
	for _, test := range []struct{ fill, want woxui.Color }{
		{black, white}, {white, black},
		{woxui.Color{G: 255, A: 255}, black},
		{woxui.Color{B: 255, A: 255}, white},
		{woxui.Color{R: 117, G: 117, B: 117, A: 255}, white},
		{woxui.Color{R: 118, G: 118, B: 118, A: 255}, black},
	} {
		if got := MonochromeForeground(test.fill); got != test.want {
			t.Errorf("foreground on %+v = %+v, want %+v", test.fill, got, test.want)
		}
	}
}

func TestThemeBackgroundUsesAppBackgroundColor(t *testing.T) {
	fallback := woxui.Color{R: 24, G: 29, B: 38, A: 242}
	if got := ThemeBackground(fallback); got != fallback {
		t.Fatalf("empty provider = %#v, want fallback %#v", got, fallback)
	}

	SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "rgba(22, 22, 26, 0.52)"}
	})
	defer SetThemeProvider(nil)
	got := ThemeBackground(fallback)
	want := woxui.Color{R: 22, G: 22, B: 26, A: 132}
	if got != want {
		t.Fatalf("theme background = %#v, want %#v", got, want)
	}
	chrome := CurrentThemeChrome()
	if chrome.Background != SurfaceFill(runtime.GOOS, want, false) {
		t.Fatalf("chrome background = %#v, want SurfaceFill of theme AppBackgroundColor", chrome.Background)
	}
	if runtime.GOOS == "linux" && !woxui.HasNativeWindowMaterial() && chrome.Background.A != 255 {
		t.Fatalf("linux chrome background = %#v, want opaque when compositor blur is unavailable", chrome.Background)
	}
}

func TestCurrentThemeChromeUsesOverlayColors(t *testing.T) {
	SetThemeProvider(func() common.Theme {
		return common.Theme{
			AppBackgroundColor:     "transparent",
			ActionItemFontColor:    "#FFFFFF",
			OverlayBackgroundColor: "#F5F1E9",
			OverlayFontColor:       "#293F50",
		}
	})
	defer SetThemeProvider(nil)
	chrome := CurrentThemeChrome()
	if !chrome.Light {
		t.Fatal("opaque cream overlay fill should request the light appearance")
	}
	wantBackground := SurfaceFill(runtime.GOOS, woxui.Color{R: 0xF5, G: 0xF1, B: 0xE9, A: 255}, true)
	if chrome.Background != wantBackground {
		t.Fatalf("overlay background = %#v, want %#v", chrome.Background, wantBackground)
	}
	if chrome.Foreground != (woxui.Color{R: 0x29, G: 0x3F, B: 0x50, A: 255}) {
		t.Fatalf("overlay foreground = %#v, want #293F50", chrome.Foreground)
	}
}

func TestCurrentThemeChromeFollowsLightAppearance(t *testing.T) {
	SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "#F5F5F5", ToolbarFontColor: "#1C1C1E"}
	})
	defer SetThemeProvider(nil)
	chrome := CurrentThemeChrome()
	if !chrome.Light || chrome.Background != (woxui.Color{R: 0xF5, G: 0xF5, B: 0xF5, A: 255}) {
		t.Fatalf("light chrome = %#v, want a light AppBackgroundColor", chrome)
	}
	if chrome.Foreground != (woxui.Color{R: 0x1C, G: 0x1C, B: 0x1E, A: 255}) {
		t.Fatalf("light foreground = %#v, want toolbar text", chrome.Foreground)
	}
}

func TestApplyThemeAppearanceFollowsLightTheme(t *testing.T) {
	SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "#F5F5F5"}
	})
	defer SetThemeProvider(nil)
	options := WindowOptions{}
	ApplyThemeAppearance(&options)
	if !options.LightAppearance || !options.FollowsThemeAppearance {
		t.Fatalf("appearance = light %v follow %v, want the light Wox theme", options.LightAppearance, options.FollowsThemeAppearance)
	}
}

func TestColorIsDark(t *testing.T) {
	if !ColorIsDark(woxui.Color{R: 22, G: 22, B: 26, A: 133}) {
		t.Fatal("dark wash should request the dark window appearance")
	}
	if ColorIsDark(woxui.Color{R: 245, G: 245, B: 247, A: 200}) {
		t.Fatal("light wash should request the light window appearance")
	}
}

func TestParseThemeCSSColor(t *testing.T) {
	if color := parseThemeCSSColor("#1F242E", woxui.Color{R: 1, G: 2, B: 3, A: 4}); color.R != 0x1F || color.G != 0x24 || color.B != 0x2E || color.A != 255 {
		t.Fatalf("hex color = %+v, want #1F242E", color)
	}
	if color := parseThemeCSSColor("rgba(31, 36, 46, 0.5)", woxui.Color{}); color.R != 31 || color.G != 36 || color.B != 46 || color.A != 127 {
		t.Fatalf("rgba color = %+v, want rgba(31,36,46,0.5)", color)
	}
	fallback := woxui.Color{R: 9, G: 8, B: 7, A: 6}
	if color := parseThemeCSSColor("not-a-color", fallback); color != fallback {
		t.Fatalf("invalid color = %+v, want fallback %+v", color, fallback)
	}
}

func TestCurrentThemeControlColorsKeepsHighContrastAccent(t *testing.T) {
	themes := []struct {
		file       string
		wantAccent woxui.Color
	}{
		{file: "glass.json", wantAccent: woxui.Color{R: 0xF7, G: 0xF7, B: 0xF8, A: 255}},
		{file: "jade.json", wantAccent: woxui.Color{R: 0x70, G: 0xD6, B: 0xA6, A: 255}},
		{file: "dark.json", wantAccent: woxui.Color{R: 0x00, G: 0xA8, B: 0x8E, A: 255}},
		{file: "light.json", wantAccent: woxui.Color{R: 0x3A, G: 0x6B, B: 0xA6, A: 255}},
	}
	defer SetThemeProvider(nil)
	for _, tc := range themes {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "resource", "themes", tc.file))
			if err != nil {
				t.Fatalf("read theme %s: %v", tc.file, err)
			}
			var theme common.Theme
			if err := json.Unmarshal(raw, &theme); err != nil {
				t.Fatalf("unmarshal theme %s: %v", tc.file, err)
			}
			SetThemeProvider(func() common.Theme { return theme })
			chrome := CurrentThemeChrome()
			colors := CurrentThemeControlColors(chrome)

			backdrop := woxui.Color{R: 0xF5, G: 0xF5, B: 0xF5, A: 255}
			if !chrome.Light {
				backdrop = woxui.Color{R: 0x12, G: 0x12, B: 0x14, A: 255}
			}
			surface := opaqueOver(chrome.Background, backdrop)
			if got := contrastRatio(colors.Accent, surface); got < 3.0 {
				t.Fatalf("accent %+v contrast against surface %+v = %.2f, want >= 3.0", colors.Accent, surface, got)
			}
			if got := contrastRatio(colors.AccentText, colors.Accent); got < 4.5 {
				t.Fatalf("accentText %+v contrast against accent %+v = %.2f, want >= 4.5", colors.AccentText, colors.Accent, got)
			}
			if colors.Accent != tc.wantAccent {
				t.Fatalf("accent = %+v, want %+v", colors.Accent, tc.wantAccent)
			}
		})
	}
}

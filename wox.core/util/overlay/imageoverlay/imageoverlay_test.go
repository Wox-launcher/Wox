package imageoverlay

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"wox/common"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/overlay"
	"wox/util/screen"
)

func TestImageOverlayTitleUsesSourceName(t *testing.T) {
	if title := imageOverlayTitle(common.NewWoxImageAbsolutePath(filepath.Join("screenshots", "capture.png"))); title != "capture.png" {
		t.Fatalf("file title = %q, want capture.png", title)
	}
	if title := imageOverlayTitle(common.NewWoxImageUrl("https://example.com/images/photo.jpg")); title != "photo.jpg" {
		t.Fatalf("URL title = %q, want photo.jpg", title)
	}
}

func TestParseImageOverlayCSSColor(t *testing.T) {
	if color := parseImageOverlayCSSColor("#1F242E", woxui.Color{R: 1, G: 2, B: 3, A: 4}); color.R != 0x1F || color.G != 0x24 || color.B != 0x2E || color.A != 255 {
		t.Fatalf("hex color = %+v, want #1F242E", color)
	}
	if color := parseImageOverlayCSSColor("rgba(31, 36, 46, 0.5)", woxui.Color{}); color.R != 31 || color.G != 36 || color.B != 46 || color.A != 127 {
		t.Fatalf("rgba color = %+v, want rgba(31,36,46,0.5)", color)
	}
	fallback := woxui.Color{R: 9, G: 8, B: 7, A: 6}
	if color := parseImageOverlayCSSColor("not-a-color", fallback); color != fallback {
		t.Fatalf("invalid color = %+v, want fallback %+v", color, fallback)
	}
}

func TestImageOverlayThemeColorsFollowsProvider(t *testing.T) {
	SetThemeProvider(func() common.Theme {
		return common.Theme{
			AppBackgroundColor:             "#112233",
			ActionContainerBackgroundColor: "#112233",
			ActionItemFontColor:            "#445566",
			PreviewSplitLineColor:          "rgba(1, 2, 3, 0.25)",
		}
	})
	defer SetThemeProvider(nil)
	colors := imageOverlayThemeColors()
	if colors.Background != (woxui.Color{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("background = %+v, want #112233", colors.Background)
	}
	if colors.Foreground != (woxui.Color{R: 0x44, G: 0x55, B: 0x66, A: 255}) {
		t.Fatalf("foreground = %+v, want #445566", colors.Foreground)
	}
	if colors.Border.A != 63 {
		t.Fatalf("border alpha = %v, want 63", colors.Border.A)
	}
	if !colors.Dark {
		t.Fatal("dark background should report a dark theme")
	}
	SetThemeProvider(func() common.Theme {
		return common.Theme{
			AppBackgroundColor:             "#F5F5F5",
			ActionContainerBackgroundColor: "#112233",
		}
	})
	light := imageOverlayThemeColors()
	if light.Dark {
		t.Fatal("light AppBackgroundColor should request a light overlay appearance")
	}
	if light.Background != (woxui.Color{R: 0xF5, G: 0xF5, B: 0xF5, A: 255}) {
		t.Fatalf("light background = %+v, want AppBackgroundColor #F5F5F5", light.Background)
	}
	SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "rgba(22, 22, 26, 0.52)"}
	})
	translucent := imageOverlayThemeColors()
	if translucent.Background != overlay.SurfaceFill(runtime.GOOS, woxui.Color{R: 22, G: 22, B: 26, A: 132}, false) {
		t.Fatalf("translucent background = %+v, want SurfaceFill of AppBackgroundColor", translucent.Background)
	}
	if runtime.GOOS == "linux" && !woxui.HasNativeWindowMaterial() && translucent.Background.A != 255 {
		t.Fatalf("linux image overlay background = %+v, want opaque when compositor blur is unavailable", translucent.Background)
	}
	SetThemeProvider(nil)
	fallback := imageOverlayThemeColors()
	if fallback.Background != (woxui.Color{R: 24, G: 24, B: 26, A: 255}) {
		t.Fatalf("fallback background = %+v, want dark default", fallback.Background)
	}
}

func TestImageOverlayColorIsDark(t *testing.T) {
	if !imageOverlayColorIsDark(woxui.Color{R: 24, G: 24, B: 26, A: 255}) {
		t.Fatal("near-black color should be dark")
	}
	if imageOverlayColorIsDark(woxui.Color{R: 236, G: 240, B: 240, A: 255}) {
		t.Fatal("near-white color should not be dark")
	}
}

func TestImageOverlayMacOSTitleOmitsIcon(t *testing.T) {
	chrome := buildImageOverlayChrome(imageOverlayTitleBarProps{
		Width: 400, Height: 280, Title: "shot.png", Platform: "darwin",
		Logo:   &woxui.Image{},
		Colors: ThemeColors{Foreground: woxui.Color{A: 255}},
	}, "", nil).(woxwidget.Stack)
	title, ok := chrome.Children[3].Child.(woxwidget.Align)
	if !ok {
		t.Fatalf("macOS title = %T, want Align", chrome.Children[3].Child)
	}
	text, ok := title.Child.(woxwidget.TextBlock)
	if !ok || text.Value != "shot.png" {
		t.Fatalf("macOS title child = %#v, want title text only", title.Child)
	}
}

func TestImageOverlayChromePaintsThemeBackground(t *testing.T) {
	background := woxui.Color{R: 245, G: 245, B: 245, A: 255}
	chrome := buildImageOverlayChrome(imageOverlayTitleBarProps{
		Width: 400, Height: 280, Title: "shot.png", Platform: "darwin",
		Colors: ThemeColors{Background: background, Foreground: woxui.Color{A: 255}, Toolbar: woxui.Color{A: 255}},
	}, "", nil).(woxwidget.Stack)
	panel, ok := chrome.Children[0].Child.(woxwidget.Container)
	if !ok {
		t.Fatalf("chrome panel = %T, want Container", chrome.Children[0].Child)
	}
	if panel.Color != background {
		t.Fatalf("chrome fill = %+v, want theme AppBackgroundColor %+v", panel.Color, background)
	}
}

func TestImageOverlayChromePaintsWindowsTitleBar(t *testing.T) {
	background := woxui.Color{R: 24, G: 29, B: 38, A: 242}
	chrome := buildImageOverlayChrome(imageOverlayTitleBarProps{
		Width: 400, Height: 280, Title: "shot.png", Platform: "windows",
		Colors: ThemeColors{Background: background, Foreground: woxui.Color{A: 255}, Toolbar: woxui.Color{A: 255}},
	}, "", nil).(woxwidget.Stack)
	panel, ok := chrome.Children[0].Child.(woxwidget.Container)
	if !ok {
		t.Fatalf("Windows chrome panel = %T, want Container", chrome.Children[0].Child)
	}
	if chrome.Children[0].Top != 0 || panel.Height != 280 || panel.Color != background {
		t.Fatalf("Windows background = top %v height %v color %+v, want a full AppBackgroundColor wash", chrome.Children[0].Top, panel.Height, panel.Color)
	}
}

func TestImageOverlayChromeOmitsWidgetWindowOutline(t *testing.T) {
	for _, platform := range []string{"windows", "darwin", "linux"} {
		chrome := buildImageOverlayChrome(imageOverlayTitleBarProps{
			Width: 400, Height: 280, Title: "clipboard", Platform: platform,
			Colors: ThemeColors{Background: woxui.Color{A: 255}, Border: woxui.Color{A: 30}},
		}, "", nil).(woxwidget.Stack)
		panel, ok := chrome.Children[0].Child.(woxwidget.Container)
		if !ok {
			t.Fatalf("%s panel = %T, want Container", platform, chrome.Children[0].Child)
		}
		if panel.Radius != 0 || panel.BorderWidth != 0 || panel.BorderColor.A != 0 {
			t.Fatalf("%s panel chrome = radius %v border %v/%#v, want platform window corners only", platform, panel.Radius, panel.BorderWidth, panel.BorderColor)
		}
	}
}

func TestImageOverlayDefaultPositionUsesMouseScreenCenter(t *testing.T) {
	x, y, ok := imageOverlayDefaultPosition(screen.Size{X: -1920, Y: 0, Width: 1920, Height: 1080})
	if !ok || x != -960 || y != 540 {
		t.Fatalf("secondary screen center = (%v, %v, %v), want (-960, 540, true)", x, y, ok)
	}
	x, y, ok = imageOverlayDefaultPosition(screen.Size{X: 0, Y: 0, Width: 1440, Height: 900})
	if !ok || x != 720 || y != 450 {
		t.Fatalf("primary screen center = (%v, %v, %v), want (720, 450, true)", x, y, ok)
	}
	if _, _, ok = imageOverlayDefaultPosition(screen.Size{}); ok {
		t.Fatal("empty screen should not produce a default position")
	}
}

func TestNewRuntimeOverlayImageRetainsPackedRGBA(t *testing.T) {
	source := image.NewRGBA(image.Rect(10, 20, 12, 21))
	source.SetRGBA(10, 20, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	got, err := newRuntimeOverlayImage(source)
	if err != nil {
		t.Fatal(err)
	}
	if got.Width != 2 || got.Height != 1 {
		t.Fatalf("runtime image size = %dx%d, want 2x1", got.Width, got.Height)
	}
	if pixel := got.RGBAAt(1, 0); pixel.A != 0 {
		t.Fatalf("pinned image filled transparent corner: %+v", pixel)
	}
	source.SetRGBA(11, 20, color.RGBA{R: 9, G: 8, B: 7, A: 255})
	if pixel := got.RGBAAt(1, 0); pixel.R != 9 || pixel.G != 8 || pixel.B != 7 {
		t.Fatalf("retained pixel = %+v, want the composited buffer", pixel)
	}
}

func TestNormalizeImageOverlayOptionsKeepsExplicitPinPosition(t *testing.T) {
	opts := normalizeImageOverlayOptions(Options{
		AbsolutePosition: true,
		Anchor:           overlay.AnchorTopLeft,
		OffsetX:          100,
		OffsetY:          200,
	})
	if !opts.AbsolutePosition || opts.Anchor != overlay.AnchorTopLeft || opts.OffsetX != 100 || opts.OffsetY != 200 {
		t.Fatalf("explicit pin position was rewritten: %+v", opts)
	}
}

func TestFitImageOverlaySizeToScreenCapsToPointerDisplay(t *testing.T) {
	width, height := fitImageOverlaySizeToScreen(4000, 2000, screen.Size{Width: 1000, Height: 800})
	if width != 860 || height != 430 {
		t.Fatalf("fitted size = %vx%v, want 860x430", width, height)
	}
	width, height = fitImageOverlaySizeToScreen(400, 300, screen.Size{Width: 1000, Height: 800})
	if width != 400 || height != 300 {
		t.Fatalf("small image size = %vx%v, want original 400x300", width, height)
	}
}

// Enlarging a remote screenshot should decode the full cached file in the overlay owner.
func TestOverlayUsesRemoteCacheOwner(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "*.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 300, 100))); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	source := common.NewWoxImageUrl("https://example.invalid/full.png")
	opts := Options{Image: source, ResolveURL: func(_ context.Context, img common.WoxImage) (common.WoxImage, error) {
		if img.ImageData != source.ImageData {
			t.Fatal("wrong preview URL")
		}
		return common.NewWoxImageAbsolutePath(file.Name()), nil
	}}
	prepared, width, height, err := prepareImageOverlay(t.Context(), opts)
	if err != nil || prepared.filePath != file.Name() || width != 300 || height != 100 {
		t.Fatalf("prepared overlay: %+v %vx%v %v", prepared, width, height, err)
	}
	pixels, err := decodeOverlayImage(prepared)
	if err != nil || pixels.Bounds() != image.Rect(0, 0, 300, 100) {
		t.Fatalf("full size decode failed: %v", err)
	}
}

// An overlay can move displays, resize or switch appearance without reloading the document.
func TestPrepareSVGOverlayIsScalable(t *testing.T) {
	source := common.NewWoxImageSvg(`<svg viewBox="0 0 20 10"><rect width="20" height="10" fill="var(--wox-theme-icon-color)"/></svg>`)
	prepared, width, height, err := prepareImageOverlay(t.Context(), Options{Image: source})
	if err != nil || width != 20 || height != 10 || prepared.vector == nil || prepared.image != nil {
		t.Fatalf("bad vector overlay: %+v %v", prepared, err)
	}
	for _, dark := range []bool{true, false, true} {
		vector := prepared.vector.ForTheme(dark)
		if !vector.IsScalable() {
			t.Fatal("preview lost its source")
		}
		for _, width := range []int{72, 108, 144} {
			img := vector.RasterAt(width, width/2)
			if img == nil || img.Width != width || img.Height != width/2 {
				t.Fatalf("bad raster size at %d", width)
			}
			c := img.RGBAAt(width/2, width/4)
			if c.A != 255 || dark && c.R != 255 || !dark && c.R != 0 {
				t.Fatalf("dark=%v color=%+v", dark, c)
			}
		}
	}
}

package view

import (
	"image"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestAboutSettingsActionLayout keeps the license link centered beneath the primary actions.
func TestAboutSettingsActionLayout(t *testing.T) {
	icon, err := woxui.NewImage(image.NewRGBA(image.Rect(0, 0, 24, 24)))
	if err != nil {
		t.Fatal(err)
	}
	openedLicenses, openedReleases, openedBlog := false, false, false
	props := AboutSettingsProps{
		Width: woxcomponent.SettingsWindowWidth - woxcomponent.SettingsRailMaxWidth, Height: 600,
		AppIcon: icon, Version: "2.4.9", VersionLabel: "Versão 2.4.9", Theme: woxcomponent.ControlTheme{DensityScale: 1.1},
		Description: "Um launcher multiplataforma que simplesmente funciona",
		Links: []AboutLink{
			{ID: "about-open-onboarding-button", Label: "Guia inicial", Icon: icon},
			{ID: "about-link-documentation", Label: "Docs", Icon: icon},
			{ID: "about-link-blog", Label: "Blog", Icon: icon, OnTap: func() { openedBlog = true }},
			{ID: "about-link-github", Label: "GitHub", Icon: icon},
			{ID: "about-link-release-notes", Label: "Notas da versão", Icon: icon, OnTap: func() { openedReleases = true }},
		},
		Licenses: AboutLink{ID: "about-open-licenses", Label: "Licenças de código aberto", Icon: icon, OnTap: func() { openedLicenses = true }},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return AboutSettingsView(props) })
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5})

	var previous woxui.Rect
	for i, link := range props.Links {
		bounds, ok := host.BoundsForKey(woxwidget.Key(link.ID))
		if !ok || bounds.Width <= 0 || bounds.X < 0 || bounds.X+bounds.Width > props.Width {
			t.Fatalf("%s has invalid bounds %+v", link.ID, bounds)
		}
		if i > 0 && (bounds.Y != previous.Y || bounds.X < previous.X+previous.Width) {
			t.Fatalf("%s is outside the action row: previous=%+v current=%+v", link.ID, previous, bounds)
		}
		previous = bounds
	}
	license, ok := host.BoundsForKey("about-open-licenses")
	if !ok || license.Y <= previous.Y+previous.Height || license.X+license.Width/2 != props.Width/2 {
		t.Fatalf("license link is not centered below actions: %+v", license)
	}
	blog, _ := host.BoundsForKey("about-link-blog")
	for _, bounds := range []woxui.Rect{blog, previous, license} {
		point := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
	}
	if !openedBlog || !openedLicenses || !openedReleases {
		t.Fatal("blog, licenses and release notes must all be reachable")
	}

	// The loading label is informational; never offer to copy it.
	props.Version, props.VersionLabel = "", "Versão…"
	props.Width, props.Height = 380, 220
	for _, density := range []float32{.9, 1, 1.1, 1.2} {
		props.Theme.DensityScale = density
		for _, scale := range []float32{1, 1.5, 2} {
			frame := woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: scale, PixelSize: woxui.PixelSize{Width: int(props.Width * scale), Height: int(props.Height * scale)}}
			host.Frame(&woxui.DisplayList{}, frame)
			if _, ok := host.BoundsForKey("about-copy-version"); ok {
				t.Fatal("version placeholder is interactive")
			}
			first, _ := host.BoundsForKey("about-open-onboarding-button")
			last, _ := host.BoundsForKey("about-link-release-notes")
			if last.Y <= first.Y || last.X+last.Width > props.Width {
				t.Fatalf("actions did not wrap: first=%+v last=%+v", first, last)
			}
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 100, Y: 100}, Scroll: woxui.Point{Y: -800}})
			host.Frame(&woxui.DisplayList{}, frame)
			if r, ok := host.BoundsForKey("about-open-licenses"); !ok || r.Y < 0 || r.Y+r.Height > props.Height {
				t.Fatalf("license unreachable at %g/%g: %+v", density, scale, r)
			}
		}
	}
}

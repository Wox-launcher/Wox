package view

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestLauncherGridSelectedResultUsesOpaqueFocusFrame(t *testing.T) {
	active := woxui.Color{R: 20, G: 110, B: 220, A: 25}
	wantBorder := active
	wantBorder.A = 255
	result := launcherGridResultView(LauncherGridResult{ID: "wallpaper", Selected: true, Hovered: true}, LauncherGridProps{
		CellWidth: 120, CellHeight: 110, VisualWidth: 100, VisualHeight: 70, ItemPadding: 3, FrameWidth: 2, FullBleed: true, ShowTitle: true, TitleHeight: 22,
		Theme: woxcomponent.Theme{SelectedBackground: active},
	}).(woxwidget.Semantics).Child.(woxwidget.Gesture)
	children := result.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children
	visual := children[0].(woxwidget.Stack)
	iconBoundary := visual.Children[1].Child.(woxwidget.Boundary[launcherGridIconProps])
	frameBoundary := visual.Children[0].Child.(woxwidget.Boundary[launcherGridFrameProps])
	titleAlign := children[1].(woxwidget.Align)
	titleBoundary := titleAlign.Child.(woxwidget.Container).Child.(woxwidget.Boundary[launcherResultTextProps])
	frame := frameBoundary.Build(frameBoundary.Props).(woxwidget.Container)

	if frame.Color.A != 0 || frame.BorderColor != wantBorder || frame.BorderWidth != 2 || frame.Radius != 11 {
		t.Fatalf("selected grid frame = fill %#v border %#v/%.0f radius %.0f, want a transparent fill and a thin external outline", frame.Color, frame.BorderColor, frame.BorderWidth, frame.Radius)
	}
	if visual.Children[1].Left != 3 || visual.Children[1].Top != 3 || iconBoundary.Props.Radius != 8 {
		t.Fatal("the photo needs a one-unit gap between the outline and its rounded edge")
	}
	if frameBoundary.Key != LauncherResultBackgroundBoundaryKey("wallpaper") || iconBoundary.Key != LauncherResultIconBoundaryKey("wallpaper") || titleBoundary.Key != LauncherResultTitleBoundaryKey("wallpaper") {
		t.Fatalf("grid boundary keys = %q/%q/%q, want independent frame/icon/title keys", frameBoundary.Key, iconBoundary.Key, titleBoundary.Key)
	}
}

func TestLauncherGridTitleCentersUnderIcon(t *testing.T) {
	result := launcherGridResultView(LauncherGridResult{ID: "app", Title: "QQ音乐"}, LauncherGridProps{
		CellWidth: 120, CellHeight: 110, VisualWidth: 100, VisualHeight: 70, ItemPadding: 4, ShowTitle: true, TitleHeight: 22,
	}).(woxwidget.Semantics).Child.(woxwidget.Gesture)
	children := result.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children
	title := children[1].(woxwidget.Align)
	if title.Width != 108 || title.Height != 22 || title.Horizontal != 0.5 {
		t.Fatalf("grid title align = width %.0f height %.0f horizontal %.1f, want the icon frame width and centered text", title.Width, title.Height, title.Horizontal)
	}
}

func TestLauncherGridResultWiresSecondaryTap(t *testing.T) {
	tapped := false
	result := launcherGridResultView(LauncherGridResult{ID: "wallpaper", OnSecondaryTapDown: func() { tapped = true }}, LauncherGridProps{
		CellWidth: 120, CellHeight: 110, VisualWidth: 100, VisualHeight: 70,
	}).(woxwidget.Semantics).Child.(woxwidget.Gesture)

	result.OnSecondaryTapDown(woxui.Point{})
	if !tapped {
		t.Fatal("secondary tap callback was not wired to the grid result")
	}
}

func TestLauncherGridImageUsesFlutterFit(t *testing.T) {
	icon, err := woxui.NewImage(image.NewRGBA(image.Rect(0, 0, 200, 100)))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name         string
		visualWidth  float32
		visualHeight float32
		want         woxwidget.ImageFit
	}{
		{name: "square", visualWidth: 100, visualHeight: 100, want: woxwidget.ImageFitContain},
		{name: "landscape", visualWidth: 160, visualHeight: 90, want: woxwidget.ImageFitCover},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := launcherGridResultView(LauncherGridResult{ID: "wallpaper", Icon: icon}, LauncherGridProps{
				CellWidth: test.visualWidth, CellHeight: test.visualHeight, VisualWidth: test.visualWidth, VisualHeight: test.visualHeight,
			}).(woxwidget.Semantics).Child.(woxwidget.Gesture)
			visual := result.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stack)
			iconBoundary := visual.Children[1].Child.(woxwidget.Boundary[launcherGridIconProps])
			if got := iconBoundary.Build(iconBoundary.Props).(woxwidget.Image).Fit; got != test.want {
				t.Fatalf("grid image fit = %v, want %v", got, test.want)
			}
		})
	}
}

// Compare the painted bitmap across states, including edge pixels and transparent photo content.
func TestLauncherGridFocusFrameLeavesImageUnchanged(t *testing.T) {
	for _, photo := range []bool{true, false} {
		width, height, padding := 48, 48, 8
		if photo {
			width, height, padding = 80, 44, 3
		}
		src := image.NewRGBA(image.Rect(0, 0, width, height))
		ink := color.RGBA{R: 250, G: 51, B: 81, A: 255}
		draw.Draw(src, src.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
		src.SetRGBA(width/2, height/2, color.RGBA{})
		icon, err := woxui.NewImage(src)
		if err != nil {
			t.Fatal(err)
		}
		cw, ch := width+2*padding, height+2*padding
		props := LauncherGridProps{
			CellWidth: float32(cw), CellHeight: float32(ch), VisualWidth: float32(width), VisualHeight: float32(height),
			ItemPadding: float32(padding), FullBleed: photo, FrameWidth: 2,
			Theme: woxcomponent.Theme{SelectedBackground: woxui.Color{B: 255, A: 100}, ResultItemHoverBackgroundColor: &woxui.Color{G: 255, A: 6}},
		}
		result := LauncherGridResult{ID: "cell", Title: "Sample", Icon: icon}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return launcherGridResultView(result, props) })
		host.AttachServices(actionSearchHostServices{})
		defer host.Dispose()
		for _, state := range []string{"idle", "hover", "selected", "inactive"} {
			result.Selected = state == "selected" || state == "inactive"
			result.SelectionInactive = state == "inactive"
			result.Hovered = state == "hover" || state == "selected"
			list := &woxui.DisplayList{}
			host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: float32(cw), Height: float32(ch)}, PixelSize: woxui.PixelSize{Width: cw, Height: ch}, Scale: 1})
			renderer, err := woxui.NewSoftwareRenderer(cw, ch)
			if err != nil {
				t.Fatal(err)
			}
			if err := renderer.Render(list); err != nil {
				t.Fatal(err)
			}
			pixels := renderer.RGBA()
			for _, pt := range []image.Point{{padding, ch / 2}, {cw - padding - 1, ch / 2}, {cw / 2, padding}, {cw / 2, ch - padding - 1}, {cw/2 + 1, ch / 2}} {
				if got := pixels.RGBAAt(pt.X, pt.Y); got != ink {
					t.Fatalf("photo=%v state=%s: image color at %v = %v, want %v", photo, state, pt, got, ink)
				}
			}
			center := pixels.RGBAAt(cw/2, ch/2)
			if (center.A != 0) != (!photo && state != "idle") {
				t.Fatalf("photo=%v state=%s: unexpected background under transparent pixel: %v", photo, state, center)
			}
			// Sample inside the gap along the straight edge and the corner arc.
			if photo && (pixels.RGBAAt(2, ch/2).A != 0 || pixels.RGBAAt(4, 5).A != 0) {
				t.Fatalf("%s: the photo gutter or rounded corner was covered", state)
			}
			edge := pixels.RGBAAt(0, ch/2)
			if (edge.A == 255) != (state == "selected") || (edge.A > 0) != (state != "idle") {
				t.Fatalf("photo=%v state=%s: unexpected feedback on outer edge: %v", photo, state, edge)
			}
		}
	}
}

func TestLauncherGridShowsQuickSelectBadge(t *testing.T) {
	fill := woxui.Color{R: 180, G: 180, B: 190, A: 255}
	text := woxui.Color{R: 24, G: 29, B: 38, A: 255}
	semantics := launcherGridResultView(LauncherGridResult{ID: "app", QuickSelectNumber: "2"}, LauncherGridProps{
		CellWidth: 120, CellHeight: 110, VisualWidth: 100, VisualHeight: 70, ItemPadding: 4,
		TailColor: fill, Theme: woxcomponent.Theme{Background: text},
	}).(woxwidget.Semantics)
	if semantics.Value != "2" {
		t.Fatalf("grid quick select value = %q, want the visible number", semantics.Value)
	}
	result := semantics.Child.(woxwidget.Gesture)
	visual := result.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stack)
	if len(visual.Children) != 3 {
		t.Fatalf("grid visual children = %d, want frame, icon, and quick select badge", len(visual.Children))
	}
	badge := visual.Children[2].Child.(woxwidget.Align).Child.(woxwidget.Container).Child.(woxwidget.Container)
	chip := badge.Child.(woxwidget.Container)
	label := chip.Child.(woxwidget.Align).Child.(woxwidget.Text)
	if chip.Width != 20 || label.Value != "2" || chip.Color != fill || label.Color != text {
		t.Fatalf("grid quick select badge = size %.0f text %q fill %#v color %#v", chip.Width, label.Value, chip.Color, label.Color)
	}
}

func TestLauncherGridLoadingResultAnimatesSpinner(t *testing.T) {
	result := launcherGridResultView(LauncherGridResult{ID: "ai-match", Loading: true}, LauncherGridProps{
		CellWidth: 120, CellHeight: 110, VisualWidth: 100, VisualHeight: 100, Theme: woxcomponent.Theme{Cursor: woxui.Color{R: 10, G: 20, B: 30, A: 255}},
	}).(woxwidget.Semantics).Child.(woxwidget.Gesture)
	visual := result.Child.(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Stack)
	iconBoundary := visual.Children[1].Child.(woxwidget.Boundary[launcherGridIconProps])
	aligned := iconBoundary.Build(iconBoundary.Props).(woxwidget.Align)
	if _, ok := aligned.Child.(woxwidget.LoopAnimation); !ok {
		t.Fatal("loading grid result does not animate the shared loading indicator")
	}
}

func TestLauncherGridBoundaryEqualCoversAllFields(t *testing.T) {
	woxwidget.AssertEqualCoversAllFields(t, launcherGridFrameProps{})
	woxwidget.AssertEqualCoversAllFields(t, launcherGridIconProps{})
}

func TestLauncherGridThemeBackground(t *testing.T) {
	c := woxui.Color{R: 12, G: 34, B: 56, A: 100}
	result := LauncherGridResult{Selected: true, ThemeBackground: &c}
	for _, full := range []bool{false, true} {
		frame := launcherGridFrame(result, LauncherGridProps{FullBleed: full})
		if frame.BorderColor != c || !full && frame.Fill != c || full && frame.Fill.A != 0 {
			t.Fatal(frame)
		}
	}
}

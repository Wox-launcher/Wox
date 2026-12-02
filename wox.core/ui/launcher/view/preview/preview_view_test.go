package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestFullBleedPreviewUsesAvailableSpace(t *testing.T) {
	theme := woxcomponent.Theme{}
	for _, hasTags := range []bool{false, true} {
		layout := ResolvePreviewLayout(320, 240, hasTags, theme, true)
		wantHeight := float32(240)
		if hasTags {
			wantHeight -= PreviewTagHeight + PreviewTagGap
		}
		if layout.BodyWidth != 320 || layout.BodyHeight != wantHeight {
			t.Fatalf("has tags %t: layout = %#v, want 320 x %v", hasTags, layout, wantHeight)
		}
	}
	body := woxwidget.Container{Width: 320, Height: 240}
	view := PreviewView(PreviewProps{Width: 320, Height: 240, Body: body, Theme: theme, FullBleed: true}).(woxwidget.Container)
	stack := view.Child.(woxwidget.Stack)
	if view.Padding != (woxwidget.Insets{}) || stack.Width != 320 || stack.Height != 240 || stack.Children[0].Child.(woxwidget.Container).Width != body.Width {
		t.Fatalf("full-bleed view = %#v, stack = %#v", view, stack)
	}
	regular := ResolvePreviewLayout(320, 240, false, theme, false)
	if regular.BodyWidth != 292 || regular.BodyHeight != 216 {
		t.Fatalf("regular preview layout = %#v, want existing insets", regular)
	}
}

func TestPreviewLoadingCentersSharedIndicator(t *testing.T) {
	color := woxui.Color{R: 12, G: 18, B: 24, A: 255}
	loading := PreviewLoading(320, 180, color).(woxwidget.Align)
	if loading.Width != 320 || loading.Height != 180 || loading.Horizontal != 0.5 || loading.Vertical != 0.5 {
		t.Fatalf("preview loading align = %#v, want a centered placeholder", loading)
	}
	if indicator := loading.Child.(woxwidget.LoopAnimation); indicator.Key != "wox-loading-indicator" {
		t.Fatalf("preview loading child = %#v, want WoxLoadingIndicator", indicator)
	}
}

func TestPreviewImageOmitsOverlayGestureWithoutOnTap(t *testing.T) {
	view := builtPreviewImage(PreviewImageProps{Width: 200, Height: 100, Image: &woxui.Image{Width: 10, Height: 20}})
	if view.OnTap != nil {
		t.Fatal("preview image should not open an overlay when OnTap is unset")
	}
	if view.OnPointer == nil {
		t.Fatal("preview image should consume wheel zoom")
	}
}

func TestPreviewImageWrapsOverlayGestureWithOnTap(t *testing.T) {
	tapped := false
	view := builtPreviewImage(PreviewImageProps{
		Width: 200, Height: 100, Image: &woxui.Image{Width: 10, Height: 10}, OnTap: func() { tapped = true },
	})
	if view.ID != "preview-image-overlay" || view.OnTap == nil {
		t.Fatalf("preview image gesture = %+v, want overlay tap", view)
	}
	view.OnTap()
	if !tapped {
		t.Fatal("preview image tap did not fire")
	}
}

func TestPreviewImageWrapsAnimatedGIF(t *testing.T) {
	animated := decodePreviewTestGIF(t)
	view := PreviewImage(PreviewImageProps{Width: 200, Height: 100, Image: animated}).(woxwidget.Stateful)
	child := view.CreateState().Build(woxwidget.StateContext{}, PreviewImageProps{Width: 200, Height: 100, Image: animated})
	if _, ok := child.(woxwidget.FrameAnimation); !ok {
		t.Fatalf("preview image child = %T, want FrameAnimation", child)
	}
}

func decodePreviewTestGIF(t *testing.T) *woxui.Image {
	t.Helper()
	red := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.RGBA{}, color.RGBA{R: 255, A: 255}})
	blue := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.RGBA{}, color.RGBA{B: 255, A: 255}})
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			red.Set(x, y, color.RGBA{R: 255, A: 255})
			blue.Set(x, y, color.RGBA{B: 255, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, &gif.GIF{
		Image:     []*image.Paletted{red, blue},
		Delay:     []int{10, 10},
		LoopCount: 0,
		Config:    image.Config{ColorModel: red.Palette, Width: 8, Height: 8},
	}); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	decoded, err := woxui.DecodeImage(bytes.NewReader(encoded.Bytes()))
	if err != nil || !decoded.IsAnimated() {
		t.Fatalf("decode gif: animated=%t err=%v", decoded != nil && decoded.IsAnimated(), err)
	}
	return decoded
}

func builtPreviewImage(props PreviewImageProps) woxwidget.Gesture {
	view := PreviewImage(props).(woxwidget.Stateful)
	return view.CreateState().Build(woxwidget.StateContext{}, props).(woxwidget.Gesture)
}

func TestPreviewSurfaceUsesFlutterTranslucentFill(t *testing.T) {
	theme := woxcomponent.Theme{
		Background:   woxui.Color{R: 12, G: 18, B: 24, A: 180},
		PreviewText:  woxui.Color{R: 220, G: 230, B: 240, A: 64},
		PreviewSplit: woxui.Color{R: 100, G: 110, B: 120, A: 32},
	}
	surface := previewSurface(woxwidget.Container{}, theme, 320, 180).(woxwidget.Container)

	if surface.Radius != previewSurfaceRadius || surface.BorderWidth != previewSurfaceBorderWidth || surface.Padding != woxwidget.UniformInsets(previewSurfaceBorderWidth) {
		t.Fatalf("preview shell = radius %v border %v padding %#v, want concentric %v/%v inset", surface.Radius, surface.BorderWidth, surface.Padding, previewSurfaceRadius, previewSurfaceBorderWidth)
	}
	if surface.BorderColor.A != 115 || surface.BorderWidth != 1 {
		t.Fatalf("preview border = %#v at %v, want Flutter 0.45 alpha 1px stroke", surface.BorderColor, surface.BorderWidth)
	}
	if surface.Color != (woxui.Color{R: 220, G: 230, B: 240, A: 9}) {
		t.Fatalf("preview fill = %#v, want preview text color at Flutter 0.035 alpha", surface.Color)
	}
	if _, nestedFill := surface.Child.(woxwidget.Container); nestedFill {
		t.Fatal("preview uses a nested fill to simulate its border")
	}
}

func TestPreviewTagsScrollHorizontallyWhenOverflowing(t *testing.T) {
	tags := make([]PreviewTag, 8)
	for index := range tags {
		tags[index] = PreviewTag{Label: "tag"}
	}
	view := PreviewTags(tags, woxcomponent.Theme{}, &woxui.Window{}, 120, nil).(woxwidget.ScrollView)
	if view.Key != "preview-tags" || !view.Horizontal || !view.MapVerticalWheel {
		t.Fatalf("preview tags = key %q horizontal %v map-wheel %v, want a retained horizontal strip that accepts a vertical wheel", view.Key, view.Horizontal, view.MapVerticalWheel)
	}
	if view.Width != 120 || view.ContentWidth <= view.Width {
		t.Fatalf("preview tags geometry = viewport %.0f content %.0f, want overflowing content", view.Width, view.ContentWidth)
	}
}

func TestPreviewTagHoverUsesTooltip(t *testing.T) {
	var hovered bool
	var tooltip string
	var anchor woxui.Rect
	view := PreviewTags([]PreviewTag{{Label: "51 chars", Tooltip: "Character count"}}, woxcomponent.Theme{}, &woxui.Window{}, 300, func(inside bool, text string, bounds woxui.Rect) {
		hovered, tooltip, anchor = inside, text, bounds
	}).(woxwidget.ScrollView)
	row := view.Child.(woxwidget.Flex)
	wrapper := row.Children[0].(woxwidget.Container)
	semantics := wrapper.Child.(woxwidget.Semantics)
	if semantics.AutomationID != "preview-tag-0" || semantics.Role != woxui.AccessibilityRoleText || semantics.Label != "51 chars" || semantics.Description != "Character count" {
		t.Fatalf("preview tag semantics = %+v, want a stable hoverable tooltip target", semantics)
	}
	gesture := semantics.Child.(woxwidget.Gesture)
	wantAnchor := woxui.Rect{X: 2, Y: 3, Width: 40, Height: 26}
	gesture.OnHoverAt(true, wantAnchor)

	if !hovered || tooltip != "Character count" || anchor != wantAnchor {
		t.Fatalf("hover = %v, %q, %#v; want tooltip and anchor", hovered, tooltip, anchor)
	}
}

func TestTerminalPreviewUsesFramelessFlutterSurface(t *testing.T) {
	theme := woxcomponent.Theme{PreviewText: woxui.Color{R: 220, G: 230, B: 240, A: 255}, PreviewSplit: woxui.Color{R: 100, G: 110, B: 120, A: 255}}
	tooltip := ""
	view := TerminalPreviewView(TerminalPreviewProps{
		Width: 500, Height: 300, SessionID: "test", Command: "ping example.com", SearchOpen: true, Theme: theme,
		SearchHotkey: "Cmd+Shift+F", FullscreenHotkey: "Cmd+B", OnTagHover: func(_ bool, text string, _ woxui.Rect) { tooltip = text },
	}).(woxwidget.Container)
	if view.BorderWidth != 0 || view.Color.A != 0 || view.Padding.Left != 10 || view.Padding.Top != 10 || view.Padding.Right != 12 {
		t.Fatalf("terminal outer surface = border %.0f fill %#v padding %#v; want Flutter frameless padding", view.BorderWidth, view.Color, view.Padding)
	}
	stack := view.Child.(woxwidget.Stack)
	if stack.Width != 478 {
		t.Fatalf("terminal content width = %.0f, want 478 after outer padding", stack.Width)
	}
	content := stack.Children[0].Child.(woxwidget.Flex)
	header := content.Children[0].(woxwidget.Container).Child.(woxwidget.Container)
	if header.BorderWidth != 1 || header.Color.A == 0 {
		t.Fatalf("terminal header = border %.0f fill %#v; want framed status bar", header.BorderWidth, header.Color)
	}
	headerStack := header.Child.(woxwidget.Stack)
	command := headerStack.Children[1]
	if command.Left != 17 || command.Right != 79 || !command.StretchWidth {
		t.Fatalf("terminal command layout = left/right %.0f/%.0f stretch %v, want 17/79/true", command.Left, command.Right, command.StretchWidth)
	}
	commandAlign := command.Child.(woxwidget.Align)
	if command.Top != 0 || commandAlign.Height != 34 || commandAlign.Vertical != 0.5 {
		t.Fatalf("terminal command alignment = top %.0f child %#v, want full-height vertical center", command.Top, command.Child)
	}
	findAlign := headerStack.Children[2].Child.(woxwidget.Align)
	find := findAlign.Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if !headerStack.Children[2].AnchorRight || headerStack.Children[2].Right != 34 || !headerStack.Children[3].AnchorRight {
		t.Fatalf("terminal action anchors = find %v/%.0f fullscreen %v, want true/34/true", headerStack.Children[2].AnchorRight, headerStack.Children[2].Right, headerStack.Children[3].AnchorRight)
	}
	if findAlign.Height != 34 || findAlign.Vertical != 0.5 {
		t.Fatalf("terminal find alignment = %#v, want full-height vertical center", findAlign)
	}
	if find.Label != "Find" || find.Icon == nil || find.OnHoverAt == nil {
		t.Fatalf("terminal find action = %+v; want shared icon button", find)
	}
	find.OnHoverAt(true, woxui.Rect{})
	if tooltip != "Cmd+Shift+F" {
		t.Fatalf("terminal find tooltip = %q, want Cmd+Shift+F", tooltip)
	}
	fullscreen := headerStack.Children[3].Child.(woxwidget.Align).Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if fullscreen.Label != "Toggle fullscreen" || fullscreen.Icon == nil || fullscreen.OnHoverAt == nil {
		t.Fatalf("terminal fullscreen action = %+v; want shared icon button", fullscreen)
	}
	fullscreen.OnHoverAt(true, woxui.Rect{})
	if tooltip != "Cmd+B" {
		t.Fatalf("terminal fullscreen tooltip = %q, want Cmd+B", tooltip)
	}
	search := content.Children[1].(woxwidget.Container).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if _, ok := search.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps); !ok {
		t.Fatal("terminal find input does not reuse WoxTextField")
	}
	count := search.Children[1].(woxwidget.Semantics)
	if count.AutomationID != "launcher.preview.terminal.search.match-count" || count.Value != "0/0" {
		t.Fatalf("terminal match count semantics = %+v, want stable 0/0 state", count)
	}
	body := content.Children[2].(woxwidget.Container)
	if body.BorderWidth != 0 || body.Color.A != 0 {
		t.Fatalf("terminal output surface = border %.0f fill %#v; want transparent output", body.BorderWidth, body.Color)
	}
}

func TestTerminalHighlightSegmentsFollowWrappedLines(t *testing.T) {
	segments := terminalHighlightSegments("first ms second ms", []string{"first ms", "second ms"}, []TerminalMatch{{Start: 6, End: 8}, {Start: 16, End: 18}})
	if len(segments) != 2 || segments[0] != (terminalHighlightSegment{line: 0, start: 6, end: 8, matchIndex: 0}) || segments[1] != (terminalHighlightSegment{line: 1, start: 7, end: 9, matchIndex: 1}) {
		t.Fatalf("terminal highlight segments = %+v, want both wrapped matches", segments)
	}
}

func TestChatHeaderOpenWindowUsesOverlappingRectangles(t *testing.T) {
	opened := false
	theme := woxcomponent.Theme{ResultSubtitle: woxui.Color{R: 120, G: 130, B: 140, A: 255}}
	header := chatHeaderContent(ChatHeaderProps{
		Width: 500, Height: 48, Key: "test", ShowExit: true, ShowOpenWindow: true,
		ExitLabel: "Close", OpenWindowLabel: "Open in dedicated window", Theme: theme,
		OnExit: func() {}, OnOpenWindow: func() { opened = true }, OnDrag: func() {},
	}).(woxwidget.Container)
	stack := header.Child.(woxwidget.Stack)
	title := stack.Children[2]
	if title.Right != 84 || !title.StretchWidth {
		t.Fatalf("chat title right = %.0f, want 84 with pop-out and exit reserved", title.Right)
	}
	openChild := stack.Children[len(stack.Children)-2]
	openAlign := openChild.Child.(woxwidget.Align)
	if openChild.Right != 46 || !openChild.AnchorRight || openAlign.Height != 48 {
		t.Fatalf("chat open-window layout = right %.0f anchor %v height %.0f", openChild.Right, openChild.AnchorRight, openAlign.Height)
	}
	open := openAlign.Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if open.ID != "chat-open-window-test" || open.OnTap == nil || open.OnHoverAt == nil || open.Width != 28 || open.Height != 28 {
		t.Fatalf("chat open-window props = %+v", open)
	}
	if glyph := open.Icon.(woxwidget.Image); glyph.Source == nil || glyph.Width != 16 || glyph.Height != 16 {
		t.Fatalf("chat open-window glyph = %vx%v, want centered 16x16 overlapping rectangles", glyph.Width, glyph.Height)
	}
	if open.HoverBackground.A == 0 {
		t.Fatal("chat open-window hover background remained transparent")
	}
	open.OnTap()
	if !opened {
		t.Fatal("chat open-window tap did not request the dedicated window")
	}
}

func TestChatHeaderExitKeepsGlyphVisible(t *testing.T) {
	dragged := false
	theme := woxcomponent.Theme{ResultSubtitle: woxui.Color{R: 120, G: 130, B: 140, A: 255}}
	header := chatHeaderContent(ChatHeaderProps{Width: 500, Height: 48, Key: "test", ShowExit: true, ExitLabel: "Close", Theme: theme, OnExit: func() {}, OnDrag: func() { dragged = true }}).(woxwidget.Container)
	stack := header.Child.(woxwidget.Stack)
	backgroundDrag := stack.Children[0].Child.(woxwidget.Gesture)
	if backgroundDrag.ID != "chat-titlebar-drag-test" || backgroundDrag.OnDragStart == nil {
		t.Fatal("chat header is missing a full-width title-bar drag layer")
	}
	backgroundDrag.OnDragStart()
	if !dragged {
		t.Fatal("chat header empty space did not start window dragging")
	}
	title := stack.Children[2]
	titleAlign := title.Child.(woxwidget.Align)
	if title.Top != 0 || title.Right != 44 || !title.StretchWidth || titleAlign.Height != 48 || titleAlign.Vertical != 0.5 {
		t.Fatalf("chat title layout = top/right %.0f/%.0f stretch %v alignment %#v", title.Top, title.Right, title.StretchWidth, titleAlign)
	}
	titleDrag := titleAlign.Child.(woxwidget.Gesture)
	titleDrag.OnDragStart()
	if !dragged {
		t.Fatal("chat title drag did not start window dragging")
	}
	menu := stack.Children[1].Child.(woxwidget.Align).Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if menu.Width != 36 || menu.Height != 36 || menu.Background.A != 0 || menu.HoverBackground.A == 0 {
		t.Fatalf("chat sidebar props = %+v, want transparent hoverable 36x36 icon button", menu)
	}
	if glyph := menu.Icon.(woxwidget.Image); glyph.Source == nil || glyph.Width != 20 || glyph.Height != 20 {
		t.Fatalf("chat sidebar glyph = %vx%v, want centered 20x20", glyph.Width, glyph.Height)
	}
	exitChild := stack.Children[len(stack.Children)-1]
	exitAlign := exitChild.Child.(woxwidget.Align)
	if exitChild.Top != 0 || exitChild.Right != 6 || !exitChild.AnchorRight || exitAlign.Height != 48 || exitAlign.Vertical != 0.5 {
		t.Fatalf("chat exit layout = top/right %.0f/%.0f anchor %v alignment %#v", exitChild.Top, exitChild.Right, exitChild.AnchorRight, exitAlign)
	}
	exit := exitAlign.Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if exit.OnHoverAt == nil || exit.OnTap == nil || exit.Width != 28 || exit.Height != 28 {
		t.Fatalf("chat exit props = %+v, want hoverable 28x28 icon button", exit)
	}
	if glyph := exit.Icon.(woxwidget.Image); glyph.Source == nil || glyph.Width != 16 || glyph.Height != 16 {
		t.Fatalf("chat exit glyph = %vx%v, want centered 16x16", glyph.Width, glyph.Height)
	}
	if exit.Background.A != 0 || exit.HoverBackground.A == 0 {
		t.Fatal("chat exit hover background remained transparent")
	}
}

func TestChatModelSelectorUsesFlutterIconsAndHoverSurface(t *testing.T) {
	theme := woxcomponent.Theme{
		ResultTitle:        woxui.Color{R: 220, G: 225, B: 230, A: 255},
		SelectedBackground: woxui.Color{R: 80, G: 90, B: 100, A: 255},
	}
	props := ChatInputProps{Key: "test", Model: "deepseek-v4-pro", ModelWidth: 160, Theme: theme, OnModels: func() {}}
	state := chatModelSelectorState{hovered: true}
	semantics := state.Build(woxwidget.StateContext{}, ChatModelSelector(props).(woxwidget.Stateful).Widget).(woxwidget.Semantics)
	focusable := semantics.Child.(woxwidget.Focusable)
	gesture := focusable.Child.(woxwidget.Gesture)
	chip := gesture.Child.(woxwidget.Container)
	row := chip.Child.(woxwidget.Align).Child.(woxwidget.Flex)

	if chip.Height != 20 || chip.Radius != 4 || chip.Color.A != 40 || gesture.OnHover == nil {
		t.Fatalf("model chip = height %.0f radius %.0f color %#v; want Flutter compact hover surface", chip.Height, chip.Radius, chip.Color)
	}
	modelIcon := row.Children[0].(woxwidget.Image)
	modelText := row.Children[2].(woxwidget.Expanded).Child.(woxwidget.Align)
	modelLabel := modelText.Child.(woxwidget.TextBlock)
	arrowIcon := row.Children[4].(woxwidget.Image)
	iconColor := theme.ResultTitle
	iconColor.A = 180
	wantIcon := woxcomponent.SparklesGlyph(16, iconColor).(woxwidget.Image)
	if modelIcon.Source != wantIcon.Source || modelIcon.Width != 16 || modelText.Height != 20 || modelText.Vertical != 0.5 || modelLabel.AlignmentY != 0.5 || arrowIcon.Source == nil || arrowIcon.Width != 14 {
		t.Fatalf("model chip icons = model %.0f arrow %.0f label alignment %.1f; want 16px sparkles, 14px arrow, and centered label", modelIcon.Width, arrowIcon.Width, modelLabel.AlignmentY)
	}
	input := ChatInput(ChatInputProps{Width: 400, Height: ChatComposerHeight(0), Key: "test", Model: "deepseek-v4-pro", ModelWidth: 160, Theme: theme}).(woxwidget.Container)
	card := input.Child.(woxwidget.Container)
	toolbar := card.Child.(woxwidget.Flex).Children[2].(woxwidget.Stack)
	modelAlign := toolbar.Children[0].Child.(woxwidget.Align)
	if toolbar.Children[0].Top != 0 || modelAlign.Height != 42 || modelAlign.Vertical != 0.5 {
		t.Fatalf("model toolbar alignment = top %.0f height %.0f vertical %.1f; want native vertical centering", toolbar.Children[0].Top, modelAlign.Height, modelAlign.Vertical)
	}
}

func TestChatComposerAttachButtonSitsBeforeModel(t *testing.T) {
	theme := woxcomponent.Theme{
		ResultTitle:        woxui.Color{R: 220, G: 225, B: 230, A: 255},
		SelectedBackground: woxui.Color{R: 80, G: 90, B: 100, A: 255},
	}
	tapped := false
	input := ChatInput(ChatInputProps{
		Width: 400, Height: ChatComposerHeight(0), Key: "test", Model: "deepseek-v4-pro", ModelWidth: 160,
		AttachLabel: "Attach file", OnAttach: func() { tapped = true }, Theme: theme,
	}).(woxwidget.Container)
	card := input.Child.(woxwidget.Container)
	toolbar := card.Child.(woxwidget.Flex).Children[2].(woxwidget.Stack)
	leading := toolbar.Children[0].Child.(woxwidget.Align)
	if leading.Width != 184 || leading.Height != 42 || leading.Vertical != 0.5 {
		t.Fatalf("attach+model leading = width %.0f height %.0f vertical %.1f", leading.Width, leading.Height, leading.Vertical)
	}
	row := leading.Child.(woxwidget.Flex)
	if row.Axis != woxwidget.Horizontal || row.Gap != 4 || len(row.Children) != 2 {
		t.Fatalf("attach+model row = %+v", row)
	}
	plus := row.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if plus.ID != "chat-attach-test" || plus.Label != "Attach file" || plus.OnTap == nil || plus.Width != 20 || plus.Height != 20 || plus.Radius != 4 {
		t.Fatalf("attach button = %+v", plus)
	}
	plus.OnTap()
	if !tapped {
		t.Fatal("attach button did not fire")
	}
}

func TestChatComposerSendIconAlignmentAndActions(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		sent, stopped := 0, 0
		props := ChatInputProps{
			Width: 400, DensityScale: scale, Key: "test", Model: "model", ModelWidth: 100, SendLabel: "Send", StopLabel: "Stop",
			OnAttach: func() {}, OnSend: func() { sent++ }, OnStop: func() { stopped++ },
			Theme: woxcomponent.Theme{ResultTitle: woxui.Color{R: 220, G: 225, B: 230, A: 255}},
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatInput(props) })
		host.AttachServices(terminalPreviewHostServices{})
		frame := func() {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 120}, PixelSize: woxui.PixelSize{Width: int(400 * scale), Height: int(120 * scale)}, Scale: scale})
		}
		frame()
		attach, hasAttach := host.BoundsForKey("chat-attach-test")
		send, hasSend := host.BoundsForKey("chat-send-test")
		if !hasAttach || !hasSend || send.Y+send.Height/2 != attach.Y+attach.Height/2 || send.Width != attach.Width || send.Height != attach.Height {
			t.Fatalf("scale %v: attach %+v, send %+v", scale, attach, send)
		}
		if !host.FocusAutomationID("chat-send-test") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || sent != 1 {
			t.Fatalf("scale %v: send was not activated", scale)
		}
		props.Sending = true
		frame()
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "chat-send-test" && node.Label != "Stop" {
				t.Fatalf("scale %v: streaming action label = %q", scale, node.Label)
			}
		}
		if !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || stopped != 1 {
			t.Fatalf("scale %v: stop was not activated", scale)
		}
		props.Sending, props.Importing = false, true
		frame()
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "chat-send-test" && node.Enabled {
				t.Fatalf("scale %v: send should be disabled during import", scale)
			}
		}
		host.Dispose()
	}
}

func TestChatCatalogModelRowHighlightsOnHover(t *testing.T) {
	theme := woxcomponent.Theme{
		PreviewText:        woxui.Color{R: 220, G: 225, B: 230, A: 255},
		SelectedBackground: woxui.Color{R: 80, G: 90, B: 100, A: 255},
	}
	row := chatCatalogItem(ChatCatalogItemProps{SelectID: "model", Kind: "models", Title: "pro", OnSelect: func() {}}, 400, 38, theme, true, func(bool) {}).(woxwidget.Gesture)
	container := row.Child.(woxwidget.Container)
	aligned := container.Child.(woxwidget.Align)
	icon := aligned.Child.(woxwidget.Flex).Children[0].(woxwidget.Image)

	wantIcon := woxcomponent.SparklesGlyph(18, theme.PreviewText).(woxwidget.Image)
	if aligned.Vertical != 0.5 || row.OnHover == nil || container.Color.A != 40 || icon.Source != wantIcon.Source || icon.Width != 18 {
		t.Fatalf("hovered model row = color %#v icon %.0f; want centered hover and 18px sparkles", container.Color, icon.Width)
	}
}

type previewTagTestMeasurer struct{}

func (previewTagTestMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	return woxui.TextMetrics{Size: woxui.Size{Width: float32(len([]rune(text))) * max(style.Size/2, 1), Height: max(style.Size, 1)}}, nil
}

// TestPreviewTagsMiddleEllipsisPathKeepsCompactPillAndFullTooltip checks compact path tags and full tooltips.
func TestPreviewTagsMiddleEllipsisPathKeepsCompactPillAndFullTooltip(t *testing.T) {
	fullPath := "/Users/qianlifeng/Projects/VeryLongOrganizationWorkspace/Wox/ci/main.go"
	var hovered bool
	var tooltip string
	var anchor woxui.Rect
	view := PreviewTags([]PreviewTag{
		{Label: "GO"},
		{Label: "634 B"},
		{Label: fullPath, Tooltip: fullPath, MiddleEllipsis: true},
	}, woxcomponent.Theme{}, previewTagTestMeasurer{}, 500, func(inside bool, text string, bounds woxui.Rect) {
		hovered, tooltip, anchor = inside, text, bounds
	}).(woxwidget.ScrollView)

	row := view.Child.(woxwidget.Flex)
	if len(row.Children) != 3 {
		t.Fatalf("tag count = %d, want 3", len(row.Children))
	}
	pathWrapper := row.Children[2].(woxwidget.Container)
	if pathWrapper.Width > 220 {
		t.Fatalf("path pill width = %v, want <= 220 compact cap", pathWrapper.Width)
	}
	semantics := pathWrapper.Child.(woxwidget.Semantics)
	if semantics.Description != fullPath {
		t.Fatalf("path semantics description = %q, want full path %q", semantics.Description, fullPath)
	}
	if semantics.Label == fullPath || !strings.Contains(semantics.Label, "…") || !strings.HasSuffix(semantics.Label, "/ci/main.go") {
		t.Fatalf("path visible label = %q, want middle-ellipsized path preserving trailing segments", semantics.Label)
	}
	gesture := semantics.Child.(woxwidget.Gesture)
	pill := gesture.Child.(woxwidget.Container)
	text := pill.Child.(woxwidget.Align).Child.(woxwidget.Text)
	if text.Value != semantics.Label {
		t.Fatalf("rendered text = %q, want %q", text.Value, semantics.Label)
	}
	wantAnchor := woxui.Rect{X: 10, Y: 20, Width: pathWrapper.Width, Height: PreviewTagHeight}
	gesture.OnHoverAt(true, wantAnchor)
	if !hovered || tooltip != fullPath || anchor != wantAnchor {
		t.Fatalf("hover = (%v, %q, %#v), want full path tooltip", hovered, tooltip, anchor)
	}

	shortPath := "/tmp/a.go"
	shortView := PreviewTags([]PreviewTag{{Label: shortPath, Tooltip: shortPath, MiddleEllipsis: true}}, woxcomponent.Theme{}, previewTagTestMeasurer{}, 500, nil).(woxwidget.ScrollView)
	shortPill := shortView.Child.(woxwidget.Flex).Children[0].(woxwidget.Container)
	shortText := shortPill.Child.(woxwidget.Align).Child.(woxwidget.Text)
	if shortText.Value != shortPath || shortPill.Width >= 220 {
		t.Fatalf("short path tag = (%q, width=%v), want full text and tight pill", shortText.Value, shortPill.Width)
	}
}

// TestPreviewTagsFitScaledFooter checks that rounded density sizes share the same reserved space.
func TestPreviewTagsFitScaledFooter(t *testing.T) {
	for _, scale := range []float32{1, 1.1, 1.25, 1.5, 2} {
		theme := woxcomponent.Theme{Controls: woxcomponent.ControlTheme{DensityScale: scale}}
		panel := PreviewView(PreviewProps{Width: 320, Height: 240, Theme: theme, Tags: []PreviewTag{{Label: "OCR"}}}).(woxwidget.Container)
		stack := panel.Child.(woxwidget.Stack)
		tags := stack.Children[1]
		strip := tags.Child.(woxwidget.ScrollView)
		if tags.Top+strip.Height != stack.Height {
			t.Fatalf("density %v: footer bottom %v, available %v", scale, tags.Top+strip.Height, stack.Height)
		}
	}
}

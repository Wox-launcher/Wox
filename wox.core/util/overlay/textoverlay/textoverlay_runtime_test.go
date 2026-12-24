package textoverlay

import (
	"runtime"
	"strings"
	"testing"

	"wox/common"
	"wox/setting"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/overlay"
)

func TestRuntimeTextWindowGrowsUntilMaximumHeight(t *testing.T) {
	if height := runtimeTextWindowHeight(240, 0, 600); height != 240 {
		t.Fatalf("short content height = %v, want 240", height)
	}
	if height := runtimeTextWindowHeight(720, 0, 600); height != 600 {
		t.Fatalf("long content height = %v, want 600", height)
	}
}

// Short tooltip text can be smaller than its shortcut in both dimensions.
func TestRuntimeTextOverlayReservesWholeShortcut(t *testing.T) {
	window := &woxui.Window{}
	labels := []string{"J", "K"}
	instance := runtimeTextOverlay{options: Options{
		Message: "Go", FontSize: 9, HotkeyLabels: labels, Window: overlay.WindowOptions{Width: 300},
	}}
	layout := instance.measure(window, woxui.Rect{Width: 1200, Height: 800})
	chip, width := textOverlayHotkeyChip(window, labels, overlay.ThemeChrome{})
	box := chip.(woxwidget.Container)
	if layout.viewportHeight < box.Height || box.Width != width || layout.textWidth+runtimeTextLeadingGap+width != layout.contentSize.Width {
		t.Fatalf("shortcut %vx%v, text width %v, available %vx%v", box.Width, box.Height, layout.textWidth, layout.contentSize.Width, layout.viewportHeight)
	}
}

func TestRuntimeTextOverlayScrollableLayout(t *testing.T) {
	window := &woxui.Window{}
	workArea := woxui.Rect{Width: 1200, Height: 800}
	compactFontSize := setting.ScaleUiDensity(12, setting.UiDensityCompact)

	for _, tc := range []struct {
		name           string
		options        Options
		wantScrollable bool
		checkNoScroll  bool
	}{
		{
			name: "compact single-line tooltip",
			options: Options{
				Message:  "内置系统插件",
				FontSize: compactFontSize,
				Padding:  woxwidget.Insets{Left: 11, Top: 8, Right: 11, Bottom: 8},
				Window:   overlay.WindowOptions{MinWidth: 1, MaxWidth: 400, MaxHeight: 600},
			},
			wantScrollable: false,
			checkNoScroll:  true,
		},
		{
			name: "compact single-line quickjump dialog hint",
			options: Options{
				Message:  "可用 Wox 搜索当前文件夹，按 Cmd+G 或点击开始搜索。",
				FontSize: compactFontSize,
				Window:   overlay.WindowOptions{MaxWidth: 500},
			},
			wantScrollable: false,
		},
		{
			name: "adaptive-height overlay with title bar",
			options: Options{
				Title:    "Translate",
				Message:  "Hello",
				FontSize: 12,
				Window:   overlay.WindowOptions{MaxWidth: 400, MaxHeight: 600},
			},
			wantScrollable: false,
		},
		{
			name: "long text exceeding max height",
			options: Options{
				Message:  strings.Repeat("line\n", 30) + "line",
				FontSize: 12,
				Window:   overlay.WindowOptions{MaxWidth: 400, MaxHeight: 160},
			},
			wantScrollable: true,
		},
		{
			name: "explicit small window height",
			options: Options{
				Message:  "line1\nline2\nline3\nline4\nline5",
				FontSize: 12,
				Window:   overlay.WindowOptions{MaxWidth: 400, Height: 60},
			},
			wantScrollable: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := &runtimeTextOverlay{
				options: tc.options,
				scroll:  woxwidget.NewScrollController(0),
			}
			instance.window = window
			instance.layout = instance.measure(window, workArea)
			if instance.layout.scrollable != tc.wantScrollable {
				t.Fatalf("scrollable = %v, want %v (windowHeight=%v viewportHeight=%v textHeight=%v)",
					instance.layout.scrollable, tc.wantScrollable,
					instance.layout.windowSize.Height, instance.layout.viewportHeight,
					instance.layout.textLayout.Size.Height+runtimeTextBottomPadding)
			}
			if tc.checkNoScroll {
				root := instance.build(woxui.FrameInfo{Size: instance.layout.windowSize})
				hasScrollView := false
				walkTextOverlayWidget(root, func(widget woxwidget.Widget) {
					stateful, ok := widget.(woxwidget.Stateful)
					if !ok {
						return
					}
					if _, ok := stateful.Widget.(woxcomponent.ScrollViewProps); ok {
						hasScrollView = true
					}
				})
				if hasScrollView {
					t.Fatal("unclamped single-line tooltip unexpectedly rendered a WoxScrollView")
				}
			}
		})
	}
}

func TestTextOverlayFontSize(t *testing.T) {
	if size := textOverlayFontSize(Options{}); size != DefaultFontSize {
		t.Fatalf("default font size = %v, want %v", size, DefaultFontSize)
	}
	if size := textOverlayFontSize(Options{FontSize: 12}); size != 12 {
		t.Fatalf("custom font size = %v, want 12", size)
	}
}

func TestTextOverlayPadding(t *testing.T) {
	fallback := textOverlayPadding(Options{})
	if fallback.Left != runtimeTextPaddingX || fallback.Top != runtimeTextPaddingY {
		t.Fatalf("default padding = %+v, want %v/%v", fallback, runtimeTextPaddingX, runtimeTextPaddingY)
	}
	custom := textOverlayPadding(Options{Padding: woxwidget.Insets{Left: 11, Top: 8, Right: 11, Bottom: 8}})
	if custom.Left != 11 || custom.Top != 8 {
		t.Fatalf("custom padding = %+v, want 11/8", custom)
	}
}

func TestRuntimeTextTitleBarIsReservedForDialogStyleOverlays(t *testing.T) {
	if runtimeTextUsesTitleBar(Options{Closable: true}) {
		t.Fatal("compact auto-close notification unexpectedly uses a title bar")
	}
	if runtimeTextUsesTitleBar(Options{Closable: true, Window: overlay.WindowOptions{CloseOnEscape: true}}) {
		t.Fatal("untitled closeable overlay unexpectedly uses a title bar")
	}
	if !runtimeTextUsesTitleBar(Options{Title: "Translate", Closable: true, Window: overlay.WindowOptions{CloseOnEscape: true}}) {
		t.Fatal("titled overlay does not use a title bar")
	}
	if !runtimeTextUsesTitleBar(Options{ShowCopyButton: true}) {
		t.Fatal("copyable overlay does not use a title bar")
	}
}

func TestRuntimeTextTitleBarContainsCopyAndCloseControls(t *testing.T) {
	instance := &runtimeTextOverlay{
		options:   Options{Title: "Summarize", Closable: true, ShowCopyButton: true, Window: overlay.WindowOptions{Movable: true}},
		titleIcon: &woxui.Image{},
	}
	titleBar := instance.buildTitleBar(420, true, overlay.ThemeChrome{Foreground: woxui.Color{R: 255, G: 255, B: 255, A: 255}}).(woxwidget.Stack)
	controls := map[woxwidget.Key]bool{}
	hasTitle := false
	hasIcon := false
	hasCopyTooltip := false
	hasTitleDrag := false
	walkTextOverlayTitleBar(titleBar, func(widget woxwidget.Widget) {
		switch typed := widget.(type) {
		case woxwidget.Stateful:
			controls[typed.Key] = true
			if typed.Key == "text-overlay-copy" {
				hasCopyTooltip = typed.Widget.(woxcomponent.IconButtonProps).OnHoverAt != nil
			}
		case woxwidget.TextBlock:
			hasTitle = typed.Value == "Summarize"
		case woxwidget.Image:
			hasIcon = true
		case woxwidget.Gesture:
			if typed.ID == "text-overlay-title-drag" && typed.OnDragStart != nil {
				hasTitleDrag = true
			}
		}
	})
	for _, key := range []woxwidget.Key{"text-overlay-copy", "text-overlay-close"} {
		if !controls[key] {
			t.Fatalf("text overlay title bar missing %q", key)
		}
	}
	if !hasTitle || !hasIcon {
		t.Fatalf("text overlay title bar title/icon = %v/%v, want both", hasTitle, hasIcon)
	}
	if !hasCopyTooltip {
		t.Fatal("text overlay copy button does not expose a tooltip hover trigger")
	}
	if !hasTitleDrag {
		t.Fatal("movable text overlay title bar is not a window-drag target")
	}
}

func TestRuntimeTextTitleBarRemainsDraggableWhenBodyIsClickable(t *testing.T) {
	instance := &runtimeTextOverlay{
		layout: runtimeTextLayout{
			windowSize:     woxui.Size{Width: 420, Height: 160},
			contentSize:    woxui.Size{Width: 384, Height: 96},
			titleBarHeight: runtimeTextTitleBarHeight,
			viewportHeight: 96,
			textWidth:      384,
		},
		options: Options{
			Title: "Translate", Closable: true, ShowCopyButton: true,
			OnClick: func() bool { return true },
			Window:  overlay.WindowOptions{Movable: true},
		},
	}
	root := instance.build(woxui.FrameInfo{Size: woxui.Size{Width: 420, Height: 160}}).(woxwidget.Gesture)
	if root.ID != "text-overlay-click" {
		t.Fatalf("root id = %q, want text-overlay-click", root.ID)
	}
	stack := root.Child.(woxwidget.Stack)
	var titleBar woxwidget.Stack
	found := false
	for _, child := range stack.Children {
		inner, ok := child.Child.(woxwidget.Stack)
		if !ok || inner.Height != runtimeTextTitleBarHeight {
			continue
		}
		titleBar = inner
		found = true
		break
	}
	if !found {
		t.Fatal("clickable text overlay is missing its title bar")
	}
	drag, ok := titleBar.Children[0].Child.(woxwidget.Gesture)
	if !ok || drag.ID != "text-overlay-title-drag" || drag.OnDragStart == nil {
		t.Fatal("clickable text overlay title bar is not draggable")
	}
}

func TestTextOverlayTitleSlotFollowsPlatformChrome(t *testing.T) {
	left, slot, horizontal := textOverlayTitleSlot("darwin", 420, 44, 300)
	if left != 0 || slot != 420 || horizontal != 0.5 {
		t.Fatalf("macOS title slot = left %v width %v align %v, want centered in the window", left, slot, horizontal)
	}
	left, slot, horizontal = textOverlayTitleSlot("windows", 420, 12, 300)
	if left != 12 || slot != 300 || horizontal != 0 {
		t.Fatalf("Windows title slot = left %v width %v align %v, want a leading cluster", left, slot, horizontal)
	}
}

func TestRuntimeTextTitleBarCentersTitleAndIcon(t *testing.T) {
	instance := &runtimeTextOverlay{
		options:   Options{Title: "翻译并显示", Closable: true},
		titleIcon: &woxui.Image{},
	}
	titleBar := instance.buildTitleBar(420, true, overlay.ThemeChrome{Foreground: woxui.Color{A: 255}}).(woxwidget.Stack)
	var cluster woxwidget.Align
	var clusterLeft float32
	found := false
	for _, child := range titleBar.Children {
		align, ok := child.Child.(woxwidget.Align)
		if !ok || align.Height != runtimeTextTitleBarHeight {
			continue
		}
		cluster = align
		clusterLeft = child.Left
		found = true
		break
	}
	if !found || cluster.Vertical != 0.5 {
		t.Fatalf("title cluster = %#v, want a full-height vertically centered row", cluster)
	}
	if runtime.GOOS == "darwin" {
		if cluster.Horizontal != 0.5 || cluster.Width != 420 || clusterLeft != 0 {
			t.Fatalf("macOS title cluster = left %v width %v align %v, want centered in the window", clusterLeft, cluster.Width, cluster.Horizontal)
		}
	} else if cluster.Horizontal != 0 || clusterLeft != 12 {
		t.Fatalf("title cluster = left %v align %v, want a leading Windows/Linux cluster", clusterLeft, cluster.Horizontal)
	}
	row, ok := cluster.Child.(woxwidget.Flex)
	if !ok || row.Axis != woxwidget.Horizontal || row.CrossAxisAlignment != woxwidget.CrossAxisCenter || len(row.Children) != 2 {
		t.Fatalf("title row = %#v, want icon and label on one centered line", cluster.Child)
	}
}

func walkTextOverlayTitleBar(widget woxwidget.Widget, visit func(woxwidget.Widget)) {
	visit(widget)
	switch typed := widget.(type) {
	case woxwidget.Stack:
		for _, child := range typed.Children {
			walkTextOverlayTitleBar(child.Child, visit)
		}
	case woxwidget.Align:
		walkTextOverlayTitleBar(typed.Child, visit)
	case woxwidget.Flex:
		for _, child := range typed.Children {
			walkTextOverlayTitleBar(child, visit)
		}
	case woxwidget.Container:
		walkTextOverlayTitleBar(typed.Child, visit)
	case woxwidget.Gesture:
		walkTextOverlayTitleBar(typed.Child, visit)
	}
}

func TestRuntimeTextTitleBarOmitsDragWhenNotMovable(t *testing.T) {
	instance := &runtimeTextOverlay{
		options: Options{Title: "Translate", Closable: true, ShowCopyButton: true},
	}
	titleBar := instance.buildTitleBar(420, true, overlay.ThemeChrome{Foreground: woxui.Color{R: 255, G: 255, B: 255, A: 255}}).(woxwidget.Stack)
	if _, ok := titleBar.Children[0].Child.(woxwidget.Gesture); ok {
		t.Fatal("fixed text overlay title bar unexpectedly starts window dragging")
	}
}

func TestRuntimeTextDefaultFontIsReadable(t *testing.T) {
	if DefaultFontSize != 14 {
		t.Fatalf("default font size = %v, want 14", DefaultFontSize)
	}
}

func TestRuntimeTextCopyTooltipIsAnchoredAboveTitleButton(t *testing.T) {
	x, y := runtimeTextCopyTooltipAnchor(woxui.Rect{X: 100, Y: 200}, woxui.Rect{X: 320, Y: 4, Width: 32, Height: 32})
	if x != 436 || y != 200 {
		t.Fatalf("copy tooltip anchor = (%v, %v), want (436, 200)", x, y)
	}
}

func TestRuntimeTextWindowChromeDefersToSystemCorners(t *testing.T) {
	for _, goos := range []string{"windows", "darwin"} {
		radius, borderWidth, borderColor := textOverlayWindowChrome(goos, runtimeTextSystemCornerRadius)
		if radius != 0 || borderWidth != 0 || borderColor.A != 0 {
			t.Fatalf("%s chrome = radius %v border %v/%#v, want system window corners only", goos, radius, borderWidth, borderColor)
		}
	}
}

func TestRuntimeTextWindowChromeStrokesLinuxAlphaCorners(t *testing.T) {
	// Supply both Linux radius outcomes independently of the test host's compositor.
	radius, borderWidth, borderColor := textOverlayWindowChrome("linux", 0)
	if radius != 0 || borderWidth != 0 || borderColor.A != 0 {
		t.Errorf("linux compositor blur chrome = radius %v border %v/%#v, want square corners", radius, borderWidth, borderColor)
	}
	radius, borderWidth, borderColor = textOverlayWindowChrome("linux", runtimeTextSystemCornerRadius)
	if radius != runtimeTextSystemCornerRadius || borderWidth != 1 || borderColor.A != 30 {
		t.Errorf("linux fallback chrome = radius %v border %v/%#v, want rounded corners and a 1px stroke", radius, borderWidth, borderColor)
	}
}

func TestRuntimeTextCopyTooltipUsesWindowChrome(t *testing.T) {
	tooltip := runtimeTextCopyTooltip(80, "Copy date", woxui.TextStyle{Size: 11}, woxui.Color{R: 246, G: 246, B: 246, A: 255})
	radius, borderWidth, borderColor := runtimeTextWindowChrome()
	if tooltip.Radius != radius || tooltip.BorderWidth != borderWidth || tooltip.BorderColor != borderColor {
		t.Fatalf("copy tooltip chrome = radius %v border %v/%#v, want %+v/%v/%#v", tooltip.Radius, tooltip.BorderWidth, tooltip.BorderColor, radius, borderWidth, borderColor)
	}
	fill := textOverlaySurfaceFill()
	if tooltip.Color != fill {
		t.Fatalf("copy tooltip fill = %#v, want %#v", tooltip.Color, fill)
	}
	if tooltip.Height != runtimeTextTooltipHeight {
		t.Fatalf("copy tooltip height = %v, want %v", tooltip.Height, runtimeTextTooltipHeight)
	}
}

func TestRuntimeTextOverlayBuildUsesWindowChrome(t *testing.T) {
	instance := &runtimeTextOverlay{
		layout: runtimeTextLayout{
			windowSize:  woxui.Size{Width: 160, Height: 48},
			contentSize: woxui.Size{Width: 140, Height: 28},
			textWidth:   140,
		},
		options: Options{Message: "hello"},
	}
	root := instance.build(woxui.FrameInfo{Size: woxui.Size{Width: 160, Height: 48}}).(woxwidget.Stack)
	panel, ok := root.Children[0].Child.(woxwidget.Container)
	if !ok {
		t.Fatalf("root panel type = %T, want Container", root.Children[0].Child)
	}
	radius, borderWidth, borderColor := runtimeTextWindowChrome()
	if panel.Radius != radius || panel.BorderWidth != borderWidth || panel.BorderColor != borderColor {
		t.Fatalf("overlay panel chrome = radius %v border %v/%#v, want %v/%v/%#v", panel.Radius, panel.BorderWidth, panel.BorderColor, radius, borderWidth, borderColor)
	}
	fill := textOverlaySurfaceFill()
	if panel.Color != fill {
		t.Fatalf("overlay panel fill = %#v, want %#v", panel.Color, fill)
	}
}

func TestApplyTextOverlayThemeFollowsLightTheme(t *testing.T) {
	overlay.SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "#F5F5F5", ToolbarFontColor: "#1C1C1E"}
	})
	defer overlay.SetThemeProvider(nil)
	opts := Options{Window: overlay.WindowOptions{ID: "ai-command"}}
	applyTextOverlayTheme(&opts)
	if !opts.Window.LightAppearance || !opts.Window.FollowsThemeAppearance {
		t.Fatalf("text overlay appearance = light %v follow %v, want the light Wox theme", opts.Window.LightAppearance, opts.Window.FollowsThemeAppearance)
	}
}

func TestRuntimeTextOverlayBuildPaintsThemeBackground(t *testing.T) {
	overlay.SetThemeProvider(func() common.Theme {
		return common.Theme{AppBackgroundColor: "rgba(22, 22, 26, 0.52)"}
	})
	defer overlay.SetThemeProvider(nil)
	instance := &runtimeTextOverlay{
		layout: runtimeTextLayout{
			windowSize:  woxui.Size{Width: 160, Height: 48},
			contentSize: woxui.Size{Width: 140, Height: 28},
			textWidth:   140,
		},
		options: Options{Message: "hello"},
	}
	root := instance.build(woxui.FrameInfo{Size: woxui.Size{Width: 160, Height: 48}}).(woxwidget.Stack)
	panel := root.Children[0].Child.(woxwidget.Container)
	want := overlay.CurrentThemeChrome().Background
	if panel.Color != want || panel.Color.A == 0 {
		t.Fatalf("overlay panel fill = %#v, want theme chrome %#v", panel.Color, want)
	}
	if runtime.GOOS == "linux" && !woxui.HasNativeWindowMaterial() && panel.Color.A != 255 {
		t.Fatalf("linux overlay panel fill = %#v, want opaque when compositor blur is unavailable", panel.Color)
	}
}

// Exercise hit testing through the message as well as the surrounding panel.
func TestRuntimeTextOverlayRoutesHintClicks(t *testing.T) {
	size := woxui.Size{Width: 240, Height: 44}
	clicks := 0
	instance := &runtimeTextOverlay{
		layout: runtimeTextLayout{
			windowSize: size, contentSize: woxui.Size{Width: 204, Height: 20},
			viewportHeight: 20, textWidth: 204,
			textLayout: woxwidget.TextBlockLayout{Size: woxui.Size{Width: 204, Height: 16}, LineHeight: 16},
		},
		options: Options{Message: "Click to search this folder", OnClick: func() bool { clicks++; return true }},
	}
	host := woxwidget.NewHost(instance.build)
	host.Attach(&woxui.Window{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: size, Scale: 1})
	for i, point := range []woxui.Point{{X: 5, Y: 22}, {X: 60, Y: 22}} {
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
		if clicks != i+1 {
			t.Fatalf("click at %+v: got %d callbacks, want %d", point, clicks, i+1)
		}
	}
}

func TestTextOverlayIconTextGap(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options Options
		want    float32
	}{
		{"default", Options{Message: "message"}, runtimeTextLeadingGap},
		{"toast", Options{Message: "message", Toast: &ToastOptions{}}, textOverlayScaled(12)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := &runtimeTextOverlay{window: &woxui.Window{}, icon: &woxui.Image{}, options: tc.options}
			instance.layout = instance.measure(instance.window, woxui.Rect{Width: 800, Height: 600})
			found := false
			walkTextOverlayWidget(instance.build(woxui.FrameInfo{Size: instance.layout.windowSize}), func(widget woxwidget.Widget) {
				flex, ok := widget.(woxwidget.Flex)
				if !ok || len(flex.Children) != 2 {
					return
				}
				if _, ok := flex.Children[0].(woxwidget.Image); ok {
					found = true
					if flex.Gap != tc.want {
						t.Fatalf("icon gap = %v, want %v", flex.Gap, tc.want)
					}
				}
			})
			if !found {
				t.Fatal("icon and message row not found")
			}
		})
	}
}

// An exact fit must keep both buttons aligned. A narrower work area moves
// the action under the text without taking space from the message.
func TestToastInlineTextWidth(t *testing.T) {
	instance := &runtimeTextOverlay{
		window: &woxui.Window{}, icon: &woxui.Image{},
		options: Options{Message: "x", Toast: &ToastOptions{ActionLabel: "Go"}},
	}
	area := woxui.Rect{X: -1280, Y: -200, Width: 1280, Height: 800}
	normal := instance.measure(instance.window, area)
	area.Width = normal.windowSize.Width
	exact := instance.measure(instance.window, area)
	if exact.toast.actionBelow || exact.textWidth != normal.textWidth {
		t.Fatalf("exact fit changed row: %+v", exact)
	}
	area.Width--
	narrow := instance.measure(instance.window, area)
	if !narrow.toast.actionBelow || narrow.textWidth < exact.textWidth || narrow.windowSize.Width > area.Width {
		t.Fatalf("narrow work area: %+v", narrow)
	}
}

// The shared action and close hit targets stay centered on both kinds of short toast.
func TestToastControlAlignment(t *testing.T) {
	for _, title := range []string{"", "文件同步"} {
		instance := &runtimeTextOverlay{window: &woxui.Window{}, options: Options{Message: "OK", Toast: &ToastOptions{Title: title, ActionLabel: "Open", CloseLabel: "关闭"}}}
		instance.layout = instance.measure(instance.window, woxui.Rect{Width: 1200, Height: 800})
		toast := instance.layout.toast
		if toast.actionHeight != 24 || toast.actionPadding != 10 {
			t.Fatalf("action height %v, horizontal padding %v", toast.actionHeight, toast.actionPadding)
		}
		field, ok := findTextOverlayMessageField(instance.build(woxui.FrameInfo{Size: instance.layout.windowSize}))
		if !ok || field.TextAlignmentY != 0.5 || field.Padding.Top != field.Padding.Bottom || field.Height != field.LineHeight+field.Padding.Top+field.Padding.Bottom {
			t.Fatalf("title %q: message is not centered within its line", title)
		}
		host := woxwidget.NewHost(instance.build)
		host.Attach(instance.window)
		t.Cleanup(host.Dispose)
		for _, scale := range []float32{1, 1.5, 2} {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: instance.layout.windowSize, Scale: scale})
			a, hasAction := host.BoundsForKey("toast-action")
			c, hasClose := host.BoundsForKey("text-overlay-close")
			if !hasAction || !hasClose || c.Height != woxcomponent.SettingsCompactControlHeight || a.Height != c.Height || a.Y != c.Y || a.X+a.Width > c.X {
				t.Fatalf("title %q at scale %v: action %+v, close %+v", title, scale, a, c)
			}
		}
	}
}

// The footer aligns with the entire message column, including any scrollbar gutter.
func TestToastFooterAlignment(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		icon       *woxui.Image
	}{
		{"two lines", "a\nb", nil},
		{"plugin", "a\nb", &woxui.Image{}},
		{"scrolling", strings.Repeat("a\n", 80), &woxui.Image{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := &runtimeTextOverlay{
				window: &woxui.Window{}, icon: tc.icon, scroll: woxwidget.NewScrollController(0),
				options: Options{Message: tc.body, Toast: &ToastOptions{Title: "File", ActionLabel: "Open", CloseLabel: "Close"}},
			}
			instance.layout = instance.measure(instance.window, woxui.Rect{X: -1280, Y: -200, Width: 560, Height: 200})
			size := instance.layout.windowSize
			columnKey := woxwidget.Key("text-overlay-message")
			if instance.layout.scrollable {
				columnKey = "text-overlay-scroll"
			}
			host := woxwidget.NewHost(instance.build)
			host.Attach(instance.window)
			t.Cleanup(host.Dispose)
			for _, scale := range []float32{1, 1.5, 2} {
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: size, Scale: scale})
				a, hasAction := host.BoundsForKey("toast-action")
				c, hasClose := host.BoundsForKey("text-overlay-close")
				column, hasColumn := host.BoundsForKey(columnKey)
				if !hasColumn || !hasAction || a.X+a.Width != column.X+column.Width || a.X+a.Width != c.X-8 {
					t.Fatalf("scale %v: action %+v must align with %s %+v before close %+v", scale, a, columnKey, column, c)
				}
				if a.Y+a.Height != size.Height-12 || a.Height < woxcomponent.SettingsCompactControlHeight {
					t.Fatalf("scale %v: action %+v, want bottom inset and compact hit area in %+v", scale, a, size)
				}
				if !hasClose || c.X+c.Width != size.Width-8 || c.Y != 8 || c.Y+c.Height > a.Y {
					t.Fatalf("scale %v: close %+v, action %+v in %+v", scale, c, a, size)
				}
			}
		})
	}
}

// Scrolling applies to the full text column, including exceptionally tall plugin titles.
func TestToastOverflowKeepsActionAndTextAccessible(t *testing.T) {
	for _, tc := range []struct{ title, body string }{
		{"文件同步", strings.Repeat("File received\n", 80) + "last"},
		{strings.Repeat("title\n", 45), "last"},
	} {
		instance := &runtimeTextOverlay{window: &woxui.Window{}, scroll: woxwidget.NewScrollController(0),
			options: Options{Message: tc.body, Toast: &ToastOptions{Title: tc.title, ActionLabel: "Open"}, Window: overlay.WindowOptions{MaxWidth: 560, MaxHeight: 200}},
		}
		for _, height := range []float32{800, 144} {
			instance.layout = instance.measure(instance.window, woxui.Rect{Width: 320, Height: height})
			l := instance.layout
			if l.windowSize.Height != min(height, 200) || !l.scrollable || !l.toast.actionBelow || l.viewportHeight < l.toast.lineHeight {
				t.Fatalf("overflow geometry: %+v", l)
			}
			root := instance.build(woxui.FrameInfo{Size: l.windowSize})
			var scroller woxcomponent.ScrollViewProps
			var outsideAction bool
			walkTextOverlayWidget(root, func(child woxwidget.Widget) {
				if state, ok := child.(woxwidget.Stateful); ok && state.Key == "text-overlay-scroll" {
					scroller = state.Widget.(woxcomponent.ScrollViewProps)
				}
				if sem, ok := child.(woxwidget.Semantics); ok && sem.AutomationID == "toast-action" {
					outsideAction = true
				}
			})
			field, ok := findTextOverlayMessageField(scroller.Content)
			if !ok || !field.ReadOnly || field.Value != tc.body || field.Width != scroller.ContentViewportWidth() || !outsideAction || scroller.ContentHeight < l.toast.title.Size.Height+field.Height {
				t.Fatalf("scroll column lost content or covered the action: field=%v action=%v viewport=%v", ok, outsideAction, scroller.Height)
			}
		}
	}
}

func TestToastBuildContainsOptionalTitleAndAction(t *testing.T) {
	clicked := false
	instance := &runtimeTextOverlay{
		window: &woxui.Window{}, options: Options{Message: "message", Toast: &ToastOptions{Title: "title", ActionLabel: "open", OnAction: func() { clicked = true }}},
	}
	instance.layout = instance.measure(instance.window, woxui.Rect{Width: 800, Height: 600})
	root := instance.build(woxui.FrameInfo{Size: instance.layout.windowSize})
	field, ok := findTextOverlayMessageField(root)
	foreground := overlay.CurrentThemeChrome().Foreground
	secondary := foreground
	secondary.A = uint8(uint16(secondary.A) * 3 / 4)
	if !ok || field.TextColor != secondary || field.Style.Size != woxcomponent.SettingsSecondaryFontSize {
		t.Fatalf("titled toast message color = %+v, want secondary %+v", field.TextColor, secondary)
	}
	hasTitle, hasAction, hasActionGap := false, false, false
	walkTextOverlayWidget(root, func(child woxwidget.Widget) {
		if text, ok := child.(woxwidget.TextBlock); ok && text.Value == "title" {
			hasTitle = text.Style.Size == woxcomponent.SettingsLabelFontSize && text.Style.Weight == woxui.FontWeightSemibold
		}
		if row, ok := child.(woxwidget.Flex); ok && row.Axis == woxwidget.Horizontal && len(row.Children) == 2 {
			if button, ok := row.Children[1].(woxwidget.Semantics); ok && button.AutomationID == "toast-action" {
				hasActionGap = row.Gap == textOverlayScaled(12)
			}
		}
		if button, ok := child.(woxwidget.Semantics); ok && button.AutomationID == "toast-action" {
			hasAction = button.Label == "open"
			if focus, ok := button.Child.(woxwidget.Focusable); ok {
				focus.OnKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true})
			}
		}
	})
	if !hasTitle || !hasAction || !hasActionGap || !clicked {
		t.Fatalf("title=%v action=%v action gap=%v clicked=%v", hasTitle, hasAction, hasActionGap, clicked)
	}
	instance.options.Toast.Title = ""
	instance.layout = instance.measure(instance.window, woxui.Rect{Width: 800, Height: 600})
	root = instance.build(woxui.FrameInfo{Size: instance.layout.windowSize})
	field, ok = findTextOverlayMessageField(root)
	if !ok || field.TextColor != foreground || field.Style.Size != woxcomponent.SettingsLabelFontSize {
		t.Fatalf("untitled toast message color = %+v, want foreground %+v", field.TextColor, foreground)
	}
}

// Light material needs full foreground contrast. Dark detail remains subdued.
func TestToastDetailContrast(t *testing.T) {
	defer overlay.SetThemeProvider(nil)
	for _, theme := range []common.Theme{
		{OverlayBackgroundColor: "#181818", OverlayFontColor: "#ffffff"},
		{OverlayBackgroundColor: "#c8caca", OverlayFontColor: "#454545"},
	} {
		overlay.SetThemeProvider(func() common.Theme { return theme })
		instance := &runtimeTextOverlay{window: &woxui.Window{}, options: Options{Message: "detail", Toast: &ToastOptions{Title: "title"}}}
		instance.layout = instance.measure(instance.window, woxui.Rect{Width: 800, Height: 600})
		field, ok := findTextOverlayMessageField(instance.build(woxui.FrameInfo{Size: instance.layout.windowSize}))
		chrome := overlay.CurrentThemeChrome()
		if !ok || (chrome.Light && field.TextColor != chrome.Foreground) || (!chrome.Light && field.TextColor.A >= chrome.Foreground.A) {
			t.Fatalf("detail color %+v for %+v", field.TextColor, chrome)
		}
	}
}

func TestRuntimeTextOverlayBuildUsesSelectableMessage(t *testing.T) {
	const body = "Please provide the text to translate."
	instance := &runtimeTextOverlay{
		id: "ai-command",
		layout: runtimeTextLayout{
			windowSize:  woxui.Size{Width: 160, Height: 48},
			contentSize: woxui.Size{Width: 140, Height: 28},
			textWidth:   140,
			textLayout:  woxwidget.TextBlockLayout{Size: woxui.Size{Width: 140, Height: 20}, LineHeight: 20},
		},
		options: Options{Message: body, ShowCopyButton: true, OnClick: func() bool { return true }},
	}
	root := instance.build(woxui.FrameInfo{Size: woxui.Size{Width: 160, Height: 48}})
	field, ok := findTextOverlayMessageField(root)
	if !ok {
		t.Fatal("text overlay message is not a read-only text field")
	}
	if field.ID != "text-overlay-message-ai-command" || field.Value != body || !field.ReadOnly || !field.Transparent || !field.DisableHover {
		t.Fatalf("text overlay field = %#v, want a transparent read-only message field", field)
	}
	if field.Theme.TextSelectionBackground.A == 0 {
		t.Fatal("text overlay field is missing a selection wash")
	}
}

func TestRuntimeTextOverlayBuildKeepsCenteredPlaceholderAsTextBlock(t *testing.T) {
	instance := &runtimeTextOverlay{
		layout: runtimeTextLayout{
			windowSize:  woxui.Size{Width: 160, Height: 48},
			contentSize: woxui.Size{Width: 140, Height: 28},
			textWidth:   140,
			textLayout:  woxwidget.TextBlockLayout{Size: woxui.Size{Width: 140, Height: 20}, LineHeight: 20},
		},
		options: Options{Message: "Launching App", CenterContent: true, Loading: true},
	}
	root := instance.build(woxui.FrameInfo{Size: woxui.Size{Width: 160, Height: 48}})
	if _, ok := findTextOverlayMessageField(root); ok {
		t.Fatal("centered loading placeholder unexpectedly uses a text field")
	}
	if !findTextOverlayCenteredBlock(root) {
		t.Fatal("centered loading placeholder is not a centered text block")
	}
}

func findTextOverlayMessageField(widget woxwidget.Widget) (woxcomponent.TextFieldProps, bool) {
	var found woxcomponent.TextFieldProps
	ok := false
	walkTextOverlayWidget(widget, func(child woxwidget.Widget) {
		stateful, isStateful := child.(woxwidget.Stateful)
		if !isStateful {
			return
		}
		field, isField := stateful.Widget.(woxcomponent.TextFieldProps)
		if !isField {
			return
		}
		found = field
		ok = true
	})
	return found, ok
}

func findTextOverlayCenteredBlock(widget woxwidget.Widget) bool {
	found := false
	walkTextOverlayWidget(widget, func(child woxwidget.Widget) {
		block, ok := child.(woxwidget.TextBlock)
		if ok && block.Centered && block.Value == "Launching App" {
			found = true
		}
	})
	return found
}

func walkTextOverlayWidget(widget woxwidget.Widget, visit func(woxwidget.Widget)) {
	if widget == nil {
		return
	}
	visit(widget)
	switch typed := widget.(type) {
	case woxwidget.Stack:
		for _, child := range typed.Children {
			walkTextOverlayWidget(child.Child, visit)
		}
	case woxwidget.Align:
		walkTextOverlayWidget(typed.Child, visit)
	case woxwidget.Flex:
		for _, child := range typed.Children {
			walkTextOverlayWidget(child, visit)
		}
	case woxwidget.Container:
		walkTextOverlayWidget(typed.Child, visit)
	case woxwidget.Gesture:
		walkTextOverlayWidget(typed.Child, visit)
	case woxwidget.Semantics:
		walkTextOverlayWidget(typed.Child, visit)
	case woxwidget.Focusable:
		walkTextOverlayWidget(typed.Child, visit)
	}
}

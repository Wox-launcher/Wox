package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/ui/launcher/component"
	ui "wox/ui/runtime"
	"wox/ui/widget"
	"wox/ui/woxview"

	"github.com/stretchr/testify/require"
)

type reviewTestSurface struct{}

func (reviewTestSurface) MeasureText(text string, style ui.TextStyle) (ui.TextMetrics, error) {
	return ui.TextMetrics{Size: ui.Size{Width: float32(len([]rune(text))) * style.Size / 2, Height: style.Size}}, nil
}
func (reviewTestSurface) Invalidate() error                         { return nil }
func (reviewTestSurface) InvalidateRect(ui.Rect) error              { return nil }
func (reviewTestSurface) SetTextInputState(ui.TextInputState) error { return nil }
func (reviewTestSurface) SetPointerCursor(ui.PointerCursor) error   { return nil }
func (reviewTestSurface) UpdateAccessibility(ui.AccessibilityTree, ui.AccessibilityActionHandler) error {
	return nil
}

type reviewTestWindow struct {
	plugin.WindowDriver
	view *woxview.View
}

func (w reviewTestWindow) UpdateContent(update plugin.WindowContentUpdateOption) error {
	tree, err := woxview.Parse([]byte(update.Data))
	if err == nil {
		w.view.SetTree(tree)
	}
	return err
}

// Mount the document so a flex or scrollbar regression cannot silently move the actions offscreen.
func TestProcessReviewDocument(t *testing.T) {
	items := []plugin.ProcessReviewItem{
		{Name: "Clipboard", Icon: icons.Get(icons.SettingsPlugins), Permission: plugin.PermissionBackground, Kind: plugin.ProcessReviewPermission, Allowed: true},
		{Name: "Feed reader", Icon: common.NewWoxImageEmoji("📰"), Reason: "Refresh feeds", Permission: plugin.PermissionScheduled, Kind: plugin.ProcessReviewPermission},
	}
	tr := func(key string) string { return strings.TrimPrefix(key, "ui_") }
	dialog := processReviewDialog{items: items, tr: tr, finished: make(chan reviewOutcome, 1)}
	options := dialog.options()
	require.Equal(t, plugin.WindowPresentationOverlay, options.Window.Presentation)
	require.True(t, *options.Window.Focusable)
	require.True(t, *options.Window.Topmost)
	// Wildcard reasons can wrap onto several lines, so one request needs more than a bare checkbox row.
	require.GreaterOrEqual(t, *options.Window.Height, float64(320))
	doc := options.Content.Data
	tree, err := woxview.Parse([]byte(doc))
	require.NoError(t, err)
	require.NotNil(t, tree.TitleBar())
	require.Contains(t, doc, "Refresh feeds")
	require.Contains(t, doc, "plugin_process_allow_background")
	require.NotContains(t, doc, "Every ")
	require.NotContains(t, doc, "select_all")
	require.Equal(t, tr("ui_plugin_process_permission_intro"), tree.Root.Children[1].Children[0].Props.(*woxview.TextProps).Text)

	items[1].IntervalSeconds = 60
	withIntervalDialog := processReviewDialog{items: items, tr: tr, finished: make(chan reviewOutcome, 1)}
	withIntervalDoc := withIntervalDialog.options().Content.Data
	require.Contains(t, withIntervalDoc, "plugin_process_allow_scheduled · Every 1 min")
}

// The upgrade prompt starts with every plugin unchecked and offers bulk selection.
func TestProcessReviewMigrationDocument(t *testing.T) {
	customSvg := common.NewWoxImageSvg("<svg viewBox='0 0 24 24'><circle cx='12' cy='12' r='10'/></svg>")
	items := []plugin.ProcessReviewItem{
		{Name: "First", Icon: customSvg, Permission: plugin.PermissionBackground, Kind: plugin.ProcessReviewMigration},
		{Name: "Second", Icon: common.NewWoxImageEmoji("📰"), Permission: plugin.PermissionBackground, Kind: plugin.ProcessReviewMigration},
		{Name: "FallbackExplicit", Icon: icons.Get(icons.SettingsPlugins), Permission: plugin.PermissionBackground, Kind: plugin.ProcessReviewMigration},
	}
	for n := 0; n < 23; n++ {
		items = append(items, plugin.ProcessReviewItem{Name: "Plugin", Permission: plugin.PermissionBackground, Kind: plugin.ProcessReviewMigration})
	}
	tr := func(key string) string { return strings.TrimPrefix(key, "ui_") }
	dialog := processReviewDialog{items: items, tr: tr, finished: make(chan reviewOutcome, 1)}
	options := dialog.options()
	require.Equal(t, plugin.WindowPresentationOverlay, options.Window.Presentation)
	require.True(t, *options.Window.Focusable)
	require.True(t, *options.Window.Topmost)
	require.True(t, *options.Window.Movable)
	doc := options.Content.Data
	tree, err := woxview.Parse([]byte(doc))
	require.NoError(t, err)
	require.NotNil(t, tree.TitleBar())
	require.NotContains(t, doc, "allow_background")
	intro := tree.Root.Children[1].Children[0]
	require.Equal(t, tr("ui_plugin_process_on_demand_intro"), intro.Children[0].Props.(*woxview.TextProps).Text)
	require.Equal(t, tr("ui_plugin_process_background_guidance"), intro.Children[1].Props.(*woxview.TextProps).Text)
	list := tree.Root.Children[1].Children[1]
	require.Equal(t, items[0].Icon.ImageData, list.Children[0].Children[0].Props.(*woxview.ImageProps).Source.ImageData)
	require.Equal(t, "📰", list.Children[1].Children[0].Props.(*woxview.TextProps).Text)
	for _, rowIdx := range []int{2, 3} {
		imgProps := list.Children[rowIdx].Children[0].Props.(*woxview.ImageProps)
		require.Nil(t, imgProps.Source)
		require.Equal(t, icons.SettingsPlugins, imgProps.Icon)
		require.Equal(t, woxview.IconColorTint, imgProps.IconColorMode)
	}

	view := woxview.NewView()
	view.SetTree(tree)
	dialog.window = reviewTestWindow{view: view}
	host := widget.NewHost(func(info ui.FrameInfo) widget.Widget {
		return view.Build(woxview.BuildProps{Width: info.Size.Width, Height: info.Size.Height, Theme: component.ControlTheme{DensityScale: 1.1}, OnNodeEvent: func(event woxview.Event) {
			data, err := json.Marshal(event)
			require.NoError(t, err)
			dialog.handleEvent(plugin.WindowEvent{Type: plugin.WindowEventWoxView, Data: data})
		}})
	})
	host.AttachServices(reviewTestSurface{})
	defer host.Dispose()
	for _, size := range []ui.Size{{Width: 520, Height: 616}, {Width: 360, Height: 360}} {
		frame := ui.FrameInfo{Size: size, PixelSize: ui.PixelSize{Width: int(size.Width * 2), Height: int(size.Height * 2)}, Scale: 2}
		host.Frame(&ui.DisplayList{}, frame)
		bounds := map[string]ui.Rect{}
		for _, node := range host.Snapshot().Tree.Nodes {
			bounds[node.Label] = node.Bounds
		}
		save, cancel := bounds["save"], bounds["cancel"]
		all, none := bounds["select_all"], bounds["deselect_all"]
		require.InDelta(t, 0, all.X, 24)
		require.GreaterOrEqual(t, all.Y, size.Height-100)
		require.GreaterOrEqual(t, none.Y, all.Y)
		require.Less(t, none.X+none.Width, cancel.X)
		require.Positive(t, save.Width)
		require.Positive(t, cancel.Width)
		require.Equal(t, cancel.Y, save.Y)
		require.Less(t, cancel.X+cancel.Width, save.X)
		require.InDelta(t, size.Width, save.X+save.Width, 24)
		require.InDelta(t, size.Height, save.Y+save.Height, 24)
		tap := func(label string) {
			r := bounds[label]
			require.Positive(t, r.Height, label)
			point := ui.Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
			host.Pointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: point})
			host.Pointer(ui.PointerEvent{Kind: ui.PointerUp, Button: ui.PointerButtonPrimary, Position: point})
		}
		submit := func() []bool {
			tap("save")
			select {
			case result := <-dialog.finished:
				require.NoError(t, result.err)
				require.Len(t, result.choices, len(items))
				return result.choices
			default:
				t.Fatal("missing form submission")
				return nil
			}
		}
		if dialog.revision == 0 {
			// Nothing is checked until the user opts a plugin in.
			for _, choice := range submit() {
				require.False(t, choice)
			}
		}
		tap("select_all")
		for _, choice := range submit() {
			require.True(t, choice)
		}
		tap("deselect_all")
		for _, choice := range submit() {
			require.False(t, choice)
		}
		host.Frame(&ui.DisplayList{}, frame)
		tap("First")
		choices := submit()
		require.True(t, choices[0])
		require.False(t, choices[len(items)-1])
		tap("deselect_all")
		tap("cancel")
		require.Nil(t, (<-dialog.finished).choices)
	}
}

// The reviewed permission changes must be visible before the checkbox can approve installation.
func TestInstallPermissionReviewDocument(t *testing.T) {
	dialog := processReviewDialog{items: []plugin.ProcessReviewItem{{Kind: plugin.ProcessReviewInstall, Name: "Feed reader", Reason: "Network · feed.example"}}, tr: func(k string) string { return k }}
	require.Equal(t, "ui_plugin_install_permissions_title", dialog.title())
	doc := dialog.document()
	_, err := woxview.Parse([]byte(doc))
	require.NoError(t, err)
	require.Contains(t, doc, "ui_plugin_install_permissions_intro")
	require.Contains(t, doc, "Network · feed.example")
	require.NotContains(t, doc, "allow_background")
	require.Contains(t, doc, `"value":false`)
}

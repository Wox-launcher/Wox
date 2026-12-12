package preview

import (
	"fmt"
	"math"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestChatPickerSearchHasAccessibleName covers button-opened model and project catalogs.
func TestChatPickerSearchHasAccessibleName(t *testing.T) {
	props := ChatCatalogProps{Picker: true, Width: 280, Height: 140, Search: &woxcomponent.TextFieldProps{ID: "picker-search", Hint: "Search projects"}}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatCatalog(props) })
	host.AttachServices(terminalPreviewHostServices{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 280, Height: 140}, Scale: 1})
	for _, node := range host.Snapshot().Tree.Nodes {
		if node.AutomationID == "picker-search" {
			if node.Label != "Search projects" {
				t.Fatalf("search has no accessible name: %+v", node)
			}
			return
		}
	}
	t.Fatal("search input missing")
}

func TestChatPickerFourFiltersFitNarrowHost(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1} {
		props := ChatCatalogProps{Picker: true, Width: 260, Height: 160, DensityScale: scale, Filters: []ChatCatalogFilter{
			{ID: "all", Label: "All"}, {ID: "models", Label: "Models"}, {ID: "projects", Label: "Projects"}, {ID: "skills", Label: "Skills"},
		}}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatCatalog(props) })
		host.AttachServices(terminalPreviewHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1})
		found := 0
		for _, node := range host.Snapshot().Tree.Nodes {
			if node.AutomationID == "all" || node.AutomationID == "models" || node.AutomationID == "projects" || node.AutomationID == "skills" {
				found++
				if node.Bounds.X < 0 || node.Bounds.X+node.Bounds.Width > props.Width {
					t.Fatalf("density %g: filter %q outside picker: %+v", scale, node.AutomationID, node.Bounds)
				}
			}
		}
		host.Dispose()
		if found != 4 {
			t.Fatalf("density %g: found %d filters", scale, found)
		}
	}
}

func TestChatPickerLayoutScalesRowsAndStaysInsideNarrowHost(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1} {
		for _, dpi := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("density-%g-dpi-%g", scale, dpi), func(t *testing.T) {
				contentHeight := 3*ChatScaledSize(scale, 28) + ChatScaledSize(scale, 38) + ChatScaledSize(scale, 50) + ChatScaledSize(scale, ChatPickerSectionGap)
				height := ChatPickerHeight(contentHeight, scale, 400)
				props := ChatCatalogProps{Picker: true, Width: 280, Height: height, DensityScale: scale,
					ContentHeight: contentHeight, Filters: []ChatCatalogFilter{{ID: "all", Label: "All", Selected: true}},
					Items: []ChatCatalogItemProps{
						{SelectID: "model", Kind: "models", Picker: true, Title: "long/provider/model-name", GroupLabel: "Provider", SectionLabel: "Models", RowHeight: 38, Current: true},
						{SelectID: "skill", Kind: "skills", Picker: true, Title: "skill", Subtitle: "A longer description", GroupLabel: "Skills", SectionLabel: "Skills", RowHeight: 50},
					},
				}
				host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatCatalog(props) })
				host.AttachServices(terminalPreviewHostServices{})
				defer host.Dispose()
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{
					Size: woxui.Size{Width: 280, Height: height}, Scale: dpi,
					PixelSize: woxui.PixelSize{Width: int(280 * dpi), Height: int(height * dpi)},
				})
				found := 0
				for _, node := range host.Snapshot().Tree.Nodes {
					if node.AutomationID != "model" && node.AutomationID != "skill" {
						continue
					}
					found++
					wantHeight := ChatScaledSize(scale, 38)
					if node.AutomationID == "skill" {
						wantHeight = ChatScaledSize(scale, 50)
					}
					if math.Abs(float64(node.Bounds.Height-wantHeight)) > 0.1 {
						t.Fatalf("%s height = %g, want %g", node.AutomationID, node.Bounds.Height, wantHeight)
					}
					if node.Bounds.X < 0 || node.Bounds.X+node.Bounds.Width > 280.1 || node.Bounds.Y+node.Bounds.Height > height+0.1 {
						t.Fatalf("%s outside picker: %+v height %g", node.AutomationID, node.Bounds, height)
					}
				}
				if found != 2 {
					t.Fatalf("found %d accessible rows", found)
				}
			})
		}
	}
}

func TestChatPickerCurrentModelAndKeyboardFocusRemainIndependent(t *testing.T) {
	theme := woxcomponent.Theme{SelectedBackground: woxui.Color{R: 50, A: 255}}
	for _, current := range []bool{false, true} {
		for _, selected := range []bool{false, true} {
			item := ChatCatalogItemProps{Kind: "models", Current: current, Selected: selected}
			row := chatPickerItem(item, 300, 38, theme, false, nil).(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container)
			if (row.Color.A != 0) != selected {
				t.Fatal("current model changed the keyboard highlight")
			}
			aligned := row.Child.(woxwidget.Align)
			if aligned.Vertical != 0.5 || aligned.Height != row.Height {
				t.Fatal("picker row content is not vertically centered")
			}
			children := aligned.Child.(woxwidget.Flex).Children
			gutter := children[0].(woxwidget.Align)
			if gutter.Width != 16 || (gutter.Child != nil) != current {
				t.Fatal("only the current model should have a checkmark in the provider gutter")
			}
		}
	}
}

func TestChatPickerShowsRealIconsAndSeparatesOnlyContentTypes(t *testing.T) {
	providerIcon := &woxui.Image{}
	catalog := ChatCatalog(ChatCatalogProps{
		Picker: true, Width: 400, Height: 150, ContentHeight: 300,
		Theme: woxcomponent.Theme{ResultSubtitle: woxui.Color{A: 255}},
		Items: []ChatCatalogItemProps{
			{Kind: "models", SectionLabel: "Models", GroupLabel: "deepseek", GroupIcon: providerIcon, Picker: true, RowHeight: 38},
			{Kind: "models", SectionLabel: "Models", GroupLabel: "magpie", GroupIcon: providerIcon, Picker: true, RowHeight: 38},
			{Kind: "skills", SectionLabel: "Skills", Picker: true, RowHeight: 50},
		},
	}).(woxwidget.Container)
	body := catalog.Child.(woxwidget.Flex)
	scroll := body.Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Flex).Children
	if len(rows) != 9 {
		t.Fatalf("want type titles, provider headers, rows, whitespace and one divider; got %d", len(rows))
	}
	if title := rows[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.TextBlock).Value; title != "Models" {
		t.Fatalf("missing Models title: %q", title)
	}
	for _, index := range []int{1, 4} {
		headerAlign := rows[index].(woxwidget.Container).Child.(woxwidget.Align)
		if headerAlign.Vertical != 0.5 {
			t.Fatal("provider header is not vertically centered")
		}
		header := headerAlign.Child.(woxwidget.Flex)
		if icon := header.Children[0].(woxwidget.Image); icon.Source != providerIcon {
			t.Fatal("provider header did not use the supplied real icon")
		}
	}
	gap := rows[3].(woxwidget.Container)
	if gap.Height != ChatPickerSectionGap || gap.Child != nil || gap.Color.A != 0 {
		t.Fatal("provider boundary must be whitespace only")
	}
	divider := rows[6].(woxwidget.Align)
	line := divider.Child.(woxwidget.Container)
	if divider.Height != ChatPickerSectionGap || line.Height != 1 || line.Color.A == 0 {
		t.Fatal("model/skill boundary lost its divider")
	}
	if title := rows[7].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.TextBlock).Value; title != "Skills" {
		t.Fatalf("missing Skills title: %q", title)
	}
}

func TestMentionPickerUsesSharedDimensionsAndOriginalIcons(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1} {
		for _, width := range []float32{320, 1000} {
			props := prepareChatConversation(ChatConversationProps{ChatPreviewProps: ChatPreviewProps{
				Width: width, Height: 900,
				Catalog: &ChatCatalogProps{Picker: true, DensityScale: scale, ContentHeight: 1000},
			}})
			if props.Catalog.Width != min(width-20, ChatScaledSize(scale, 560)) || props.Catalog.Height != ChatScaledSize(scale, 420) {
				t.Fatalf("picker geometry at density %g width %g: %+v", scale, width, props.Catalog)
			}
			icon := &woxui.Image{}
			row := chatPickerItem(ChatCatalogItemProps{Kind: "files", Icon: icon, DensityScale: scale},
				280, ChatScaledSize(scale, 38), woxcomponent.Theme{}, false, nil).(woxwidget.Semantics).Child.(woxwidget.Gesture).Child.(woxwidget.Container)
			image := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Image)
			if image.Source != icon || image.Width != ChatScaledSize(scale, 20) {
				t.Fatal("mention icon source or density was lost")
			}
		}
	}
}

// Selection, missing vision support and translation length must not shift the token column.
func TestChatModelColumnsKeepTheirSlots(t *testing.T) {
	theme := woxcomponent.Theme{ResultSubtitle: woxui.Color{A: 255}, SelectedSubtitle: woxui.Color{B: 250, A: 255}}
	for _, scale := range []float32{0.9, 1, 1.1, 1.2} {
		for _, active := range []bool{false, true} {
			item := ChatCatalogItemProps{Kind: "models", SelectID: "model", Title: "provider/really-long-model-name", Subtitle: "Acme", DensityScale: scale, Current: active, Selected: active,
				Features: ChatModelFeatures{Reasoning: "Reasoning", Tools: "Tool calling", Window: "1.05M", Description: "推理 · 工具 · 1.05M"},
			}
			if active {
				item.Features.Images = "Image input"
			}
			view := chatPickerItem(item, 468, 38, theme, false, nil).(woxwidget.Semantics)
			row := view.Child.(woxwidget.Gesture)
			if row.OnHoverAt != nil || view.Description != "Acme "+item.Features.Description {
				t.Fatalf("model detail should remain accessible without a row tooltip: %+v", view)
			}
			content := row.Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
			columns := content.Children[2].(woxwidget.Flex)
			if len(columns.Children) != 4 {
				t.Fatal("inconsistent model capability columns")
			}
			for i, visible := range []bool{true, active, true} {
				slot := columns.Children[i].(woxwidget.Align)
				if slot.Width != ChatScaledSize(scale, 16) || (slot.Child != nil) != visible {
					t.Fatalf("slot %d for model %+v", i, item)
				}
				if visible && slot.Child.(woxwidget.Image).Source == nil {
					t.Fatal("missing glyph")
				}
			}
			last := columns.Children[3].(woxwidget.Align)
			window := last.Child.(woxwidget.TextBlock)
			if last.Horizontal != 1 || !window.ShrinkWrap || window.AlignmentY != 0.5 || window.Value != "1.05M" || (window.Color == theme.SelectedSubtitle) != active {
				t.Fatalf("window is not right aligned or lost its selected color: %+v", window)
			}
		}
	}
}

// A narrow history split clamps both menus; a wide chat keeps each next to its trigger.
func TestChatOptionsStayAboveTheirComposer(t *testing.T) {
	for _, width := range []float32{340, 600, 1200} {
		for _, panel := range []string{"reasoning", "context"} {
			p := prepareChatConversation(ChatConversationProps{ChatPreviewProps: ChatPreviewProps{
				Dedicated: true, Width: width, Height: 620, Panel: panel,
				Input:   ChatInputProps{Key: "menu", ModelWidth: 148, ReasoningLabel: "Auto", ContextLabel: "Usage", OnAttach: func() {}},
				Catalog: &ChatCatalogProps{Picker: true, ContentHeight: 160},
				History: &ChatCatalogProps{Width: 120, Height: 620, ShowNew: true},
			}})
			stack := ChatPreview(p).(woxwidget.Flex).Children[1].(woxwidget.Stack)
			menu := stack.Children[len(stack.Children)-1]
			left := (stack.Width - p.Input.Width) / 2
			right := left + p.Input.Width
			if menu.Left < left || menu.Left+p.Catalog.Width > right || p.Catalog.Width > 304 {
				t.Fatalf("menu escaped composer at %g: %+v", width, menu)
			}
			if panel == "context" && menu.Left+p.Catalog.Width != right {
				t.Fatal("context did not follow the right edge")
			}
			if panel == "reasoning" && width == 1200 && (p.Catalog.Width != 244 || menu.Left != left+8+24+4+148+4) {
				t.Fatal("reasoning did not follow the chip")
			}
		}
	}
}

// The pointer must be able to move between glyphs and click without losing the parent row.
func TestChatModelFeatureTooltipTargets(t *testing.T) {
	var label string
	var anchor woxui.Rect
	clicks := 0
	item := ChatCatalogItemProps{Kind: "models", Picker: true, SelectID: "model", Title: "flash",
		Features:  ChatModelFeatures{Warning: "Limited context", Reasoning: "Reasoning", Images: "Image input", Tools: "Tool calling", Window: "1.05M", WindowTooltip: "Context window · 1048576 tokens", Description: "Model capabilities"},
		OnTooltip: func(_ bool, text string, bounds woxui.Rect) { label, anchor = text, bounds },
		OnSelect:  func() { clicks++ },
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatCatalogItem(item, 468, 38, woxcomponent.Theme{}) })
	host.AttachServices(terminalPreviewHostServices{})
	defer host.Dispose()
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 468, Height: 38}, Scale: 2, PixelSize: woxui.PixelSize{Width: 936, Height: 76}})
	}
	frame()
	for _, test := range []struct{ id, want string }{
		{"name", ""}, {"warning", "Limited context"}, {"control.brain", "Reasoning"}, {"control.image", "Image input"}, {"control.build", "Tool calling"}, {"window", "Context window · 1048576 tokens"}, {"name", ""},
	} {
		box, ok := host.BoundsForKey(woxwidget.Key("model-" + test.id))
		if !ok {
			t.Fatal(test.id)
		}
		pos := woxui.Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: pos})
		frame()
		if label != test.want || (label != "" && (anchor != box || anchor.Width > 48)) {
			t.Fatalf("%s: hint %q at %+v, expected %q at %+v", test.id, label, anchor, test.want, box)
		}
		if test.id == "control.build" {
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: pos, Button: woxui.PointerButtonPrimary})
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: pos, Button: woxui.PointerButtonPrimary})
			if clicks != 1 {
				t.Fatal("hover target intercepted model selection")
			}
		}
	}
}

// A simultaneous mode and level selection should share one mode row and keep
// keyboard ownership in the menu even when the pointer focuses a mode button.
func TestChatModeAndLevelRenderTogether(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.2} {
		selected := ""
		props := ChatCatalogProps{Key: "test", Picker: true, DensityScale: scale, Width: 244, Label: "Thinking Mode",
			OnOptionKey: func(event woxui.KeyEvent) bool { selected = string(event.Key); return true }}
		rowHeight := ChatScaledSize(scale, 32)
		props.ContentHeight = 3*rowHeight + ChatScaledSize(scale, 28)
		props.Height = ChatPickerHeight(props.ContentHeight, scale, 400)
		for index, label := range []string{"Auto", "Off", "On", "Provider Default (High)", "Low"} {
			item := ChatCatalogItemProps{Picker: true, Kind: "reasoning", SelectID: label, Title: label, ModeChoice: index < 3, Current: index == 2 || index == 4, Selected: index == 4, RowHeight: 32, OnSelect: func() { selected = label }}
			if index == 3 {
				item.SectionLabel = "Reasoning Effort"
			}
			props.Items = append(props.Items, item)
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ChatCatalog(props) })
		host.AttachServices(terminalPreviewHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1})
		nodes := make(map[string]woxui.Rect)
		for _, node := range host.Snapshot().Tree.Nodes {
			nodes[node.AutomationID] = node.Bounds
			if (node.AutomationID == "On" || node.AutomationID == "Low") && !node.Selected {
				t.Fatalf("current option lost: %+v", node)
			}
		}
		on, low := nodes["On"], nodes["Low"]
		if on.Width <= 0 || low.Width <= 0 || on.Y != nodes["Auto"].Y || on.Y != nodes["Off"].Y || low.Y+low.Height > props.Height || low.Y-on.Y != 2*rowHeight+ChatScaledSize(scale, 28) {
			t.Fatalf("invalid two-part menu: %+v", nodes)
		}
		for _, kind := range []woxui.PointerEventKind{woxui.PointerDown, woxui.PointerUp} {
			host.Pointer(woxui.PointerEvent{Kind: kind, Position: woxui.Point{X: on.X + on.Width/2, Y: on.Y + on.Height/2}, Button: woxui.PointerButtonPrimary})
		}
		if selected != "On" || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || selected != string(woxui.KeyEnter) {
			t.Fatal("focused mode button took over the menu's Enter key")
		}
		host.Dispose()
	}
}

package view

import (
	"strings"

	c "wox/ui/launcher/component"
	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

const OnboardingAwakeID = "6dd42f91-009d-4d14-909c-97f25454eea7"

type OnboardingQueryKind string

const (
	OnboardingClipboard OnboardingQueryKind = "clipboard"
	OnboardingEmoji     OnboardingQueryKind = "emoji"
	OnboardingPlugins   OnboardingQueryKind = "plugins"
)

// Preview and Enabled are independent: browsing must never register a shortcut.
type OnboardingQueryHotkey struct {
	Kind                      OnboardingQueryKind
	Name, Query               string
	Keys                      []string
	Icon                      *ui.Image
	Preview, Enabled          bool
	Recording, Checking, Busy bool
	Status                    string
	Error                     bool
}

// Stack the demo below the examples when the two surfaces no longer fit side by side.
func onboardingQueryHotkeysVisual(p OnboardingProps, width float32, accent ui.Color) w.Widget {
	if len(p.QueryHotkeys) == 0 {
		return w.Container{}
	}
	scale := p.Theme.Scaled
	gap := scale(60)
	stacked := width < scale(680)
	listWidth := min(scale(380), width*.47)
	previewWidth := width - listWidth - gap
	if stacked {
		listWidth = min(width, scale(440))
		previewWidth = listWidth
	}
	rows := make([]w.Widget, 0, len(p.QueryHotkeys))
	preview := p.QueryHotkeys[0]
	var feedback w.Widget
	for i, item := range p.QueryHotkeys {
		if item.Preview {
			preview = item
		}
		if item.Status != "" {
			color := accent
			if item.Error {
				color = p.Theme.Error
			} else if item.Recording || item.Busy {
				color = p.Theme.TextSecondary
			}
			feedback = w.TextBlock{Value: item.Status, Width: width, LineHeight: scale(20), Centered: true, Style: ui.TextStyle{Size: scale(c.SettingsLabelFontSize)}, Color: color}
		}
		row := onboardingQueryRow(p, item, i, listWidth, accent)
		if !stacked {
			var arrow w.Widget
			if item.Preview {
				arrow = c.ArrowRightGlyph(scale(20), accent)
			}
			row = w.Flex{Axis: w.Horizontal, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{row, w.Align{Width: gap, Height: scale(20), Horizontal: .5, Child: arrow}}}
		}
		rows = append(rows, row)
	}
	list := w.Flex{Axis: w.Vertical, Gap: scale(10), Children: rows}
	split := w.Flex{Axis: w.Horizontal, CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{list, c.WoxLauncherDemo(onboardingQueryDemo(p, preview, previewWidth))}}
	if stacked {
		split.Axis = w.Vertical
		split.Gap = scale(16)
	}
	children := []w.Widget{split}
	if feedback != nil {
		children = append(children, feedback)
	}
	return w.Flex{Axis: w.Vertical, Gap: scale(16), CrossAxisAlignment: w.CrossAxisCenter, Children: children}
}

// The example, its keycaps and its checkbox are separate keyboard targets.
func onboardingQueryAction(id, label string, selected, disabled bool, theme c.ControlTheme, run func(), child w.Widget) w.Widget {
	key := w.Key(id)
	var actions []ui.AccessibilityAction
	if !disabled {
		actions = []ui.AccessibilityAction{ui.AccessibilityActionActivate}
	}
	return w.Semantics{Key: key, AutomationID: id, Label: label, Selected: selected, Disabled: disabled, Role: ui.AccessibilityRoleButton, Actions: actions,
		OnAction: func(a ui.AccessibilityAction, _ string) error {
			if !disabled && a == ui.AccessibilityActionActivate {
				run()
			}
			return nil
		},
		Child: w.Focusable{Key: key, Disabled: disabled, FocusRingColor: theme.Focus, FocusRingRadius: theme.Scaled(6), OnKey: func(event ui.KeyEvent) bool {
			if !disabled && event.Down && !event.Composing && event.Modifiers == 0 && (event.Key == ui.KeyEnter || event.Key == ui.KeySpace) {
				run()
				return true
			}
			return false
		}, Child: child},
	}
}

// Show the combination next to the query it fills in, keeping opt-in at the trailing edge.
func onboardingQueryRow(p OnboardingProps, item OnboardingQueryHotkey, index int, width float32, accent ui.Color) w.Widget {
	scale := p.Theme.Scaled
	id := "onboarding-query-" + string(item.Kind)
	preview := func() {
		if p.OnPreviewQueryHotkey != nil {
			p.OnPreviewQueryHotkey(index)
		}
	}
	edit := func() {
		if !item.Busy && p.OnRecordQueryHotkey != nil {
			p.OnRecordQueryHotkey(index)
		}
	}
	keyID := id + "-keys"
	keyProps := onboardingHotkeyButtonProps{id: keyID, labels: item.Keys, theme: p.Theme, window: p.Window, recording: item.Recording, errState: item.Error, onTap: edit}
	var keys w.Widget = w.Stateful{Key: w.Key(keyID), Type: (*onboardingHotkeyButtonState)(nil), Widget: keyProps, CreateState: func() w.State { return &onboardingHotkeyButtonState{} }}
	if item.Busy {
		keys, _ = c.WoxSettingsHotkey(item.Keys, p.Theme, p.Window)
	}
	keys = onboardingQueryAction(keyID, p.Labels["queryHotkeys.change"]+" "+strings.Join(item.Keys, " + "), false, item.Busy || item.Recording, p.Theme, edit, keys)
	if !item.Recording && !item.Busy {
		keys = c.WoxTooltip(c.TooltipProps{Key: w.Key(keyID + "-hint"), Message: p.Labels["queryHotkeys.change"], Theme: p.Theme, PreferAbove: true, CenterX: true, Child: keys})
	}
	queryColor := p.Theme.TextSecondary
	if item.Preview {
		queryColor = accent
	}
	detail := w.Wrap{Gap: scale(8), RunGap: scale(4), Children: []w.Widget{keys, w.Flex{Axis: w.Horizontal, Gap: scale(8), CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		w.Align{Width: scale(14), Height: scale(c.DefaultKeycapHeight), Vertical: .5, Child: w.Text{Value: "→", Style: ui.TextStyle{Size: scale(14)}, Color: p.Theme.TextSecondary}},
		w.Text{Value: item.Query, Style: ui.TextStyle{Size: scale(c.SettingsLabelFontSize)}, Color: queryColor},
	}}}}
	checkbox := c.WoxCheckbox(c.CheckboxProps{ID: id + "-enabled", Label: item.Name, Value: item.Enabled || item.Checking, Disabled: item.Busy && !item.Checking, Theme: p.Theme, OnChange: func(on bool) {
		if p.OnToggleQueryHotkey != nil {
			p.OnToggleQueryHotkey(index, on)
		}
	}})
	content := w.Flex{Axis: w.Horizontal, Gap: scale(14), CrossAxisAlignment: w.CrossAxisCenter, Children: []w.Widget{
		w.Image{Source: item.Icon, Width: scale(34), Height: scale(34), Fit: w.ImageFitContain},
		w.Expanded{Child: w.Flex{Axis: w.Vertical, Gap: scale(6), Children: []w.Widget{
			w.TextBlock{Value: item.Name, LineHeight: scale(20), Style: ui.TextStyle{Size: scale(15), Weight: ui.FontWeightSemibold}, Color: p.Theme.Text},
			detail,
		}}}, checkbox,
	}}
	surface := c.Hoverable(w.Key(id), false, func(hover bool, onHover func(bool, ui.Rect)) w.Widget {
		background := ui.Color{}
		if item.Preview {
			background = settingsColorAlpha(p.Theme.Text, 15)
		} else if hover {
			background = p.Theme.Hover
		}
		return w.Gesture{ID: id, OnTap: preview, OnHoverAt: onHover, Cursor: ui.PointerCursorHand, Child: w.Container{
			Width: width, Radius: scale(12), Color: background, Padding: w.Insets{Left: scale(16), Right: scale(16), Top: scale(19), Bottom: scale(19)}, Child: content,
		}}
	})
	return onboardingQueryAction(id, item.Name+" "+item.Query, item.Preview, false, p.Theme, preview, surface)
}

// Use the shared launcher chrome with static examples, never the user's clipboard or a live plugin query.
func onboardingQueryDemo(p OnboardingProps, item OnboardingQueryHotkey, width float32) c.LauncherDemoProps {
	scale := p.Theme.Scaled
	theme := p.PreviewTheme
	theme.Controls.DensityScale = p.Theme.DensityScale
	demo := c.LauncherDemoProps{
		Width: width, Height: scale(300), Window: p.Window, Theme: theme, Opacity: 1, ShowQuery: true, ShowToolbar: true, TransparentToolbar: true,
		Query: item.Query, QueryHeight: scale(48), QueryFontSize: scale(21), RowHeight: scale(48), ToolbarHeight: scale(38),
		ResultTitleFontSize: scale(c.ResultTitleFontSize), ResultSubtitleFontSize: scale(c.ResultSubtitleFontSize),
		QueryAccessory: w.Image{Source: item.Icon, Width: scale(26), Height: scale(26), Fit: w.ImageFitContain},
		PrimaryAction:  p.Labels["queryHotkeys.paste"], ActionMore: p.ThemePreviewMore,
	}
	if width < scale(340) {
		demo.QueryFontSize = scale(18)
	}
	var group string
	switch item.Kind {
	case OnboardingClipboard:
		group = p.Labels["queryHotkeys.today"]
		demo.RowHeight = scale(44)
		demo.Results = []c.LauncherDemoResult{
			{Title: "https://www.woxlauncher.com", Subtitle: "Wox", Icon: p.AppIcon, Selected: true},
			{Title: "Wox", Icon: p.ClipboardTextIcon},
			{Title: "#14B8A6", Glyph: "■", GlyphColor: ui.Color{R: 20, G: 184, B: 166, A: 255}},
		}
	case OnboardingEmoji:
		demo.HomepageRowHeight = scale(148)
		demo.HomepageRow = func(width float32) w.Widget {
			return demoEmojiGrid(p, width,
				demoEmojiGroup{p.Labels["queryHotkeys.travel"], []string{"🚀"}},
				demoEmojiGroup{p.Labels["queryHotkeys.ai"], []string{"🔥", "⭐", "💫", "🧑‍🚀", "💥", "🌕", "🛰️", "🛸"}},
			)
		}
	case OnboardingPlugins:
		group = p.Labels["queryHotkeys.notInstalled"]
		demo.PrimaryAction = p.Labels["plugins.install"]
		result := c.LauncherDemoResult{Title: "Awake", Subtitle: p.Labels["queryHotkeys.awake"], Icon: item.Icon, Selected: true}
		for _, plugin := range p.Plugins {
			if plugin.ID == OnboardingAwakeID {
				if plugin.Installed {
					group = p.Labels["plugins.installed"]
					demo.PrimaryAction = p.Labels["queryHotkeys.uninstall"]
				}
				if plugin.Icon != nil {
					result.Icon = plugin.Icon
				}
				result.Title = plugin.Name
				result.Subtitle = plugin.Description
			}
		}
		demo.Results = []c.LauncherDemoResult{result}
	}
	if group != "" {
		demo.HomepageRowHeight = scale(18)
		demo.HomepageRow = func(width float32) w.Widget {
			return w.Container{Width: width, Padding: w.Insets{Left: scale(8)}, Child: w.Text{Value: group, Style: ui.TextStyle{Size: scale(c.ResultGroupFontSize), Weight: ui.FontWeightSemibold}, Color: theme.ResultSubtitle}}
		}
	}
	return demo
}

type demoEmojiGroup struct {
	title  string
	emojis []string
}

// Render passive emoji tiles with the live grid's selected fill, indicator and radius.
func demoEmojiGrid(p OnboardingProps, width float32, first, second demoEmojiGroup) w.Widget {
	scale := p.Theme.Scaled
	grid := LauncherGridProps{Theme: p.PreviewTheme, VisualWidth: scale(28), VisualHeight: scale(28), ItemPadding: scale(7), FrameWidth: scale(2), DensityScale: p.Theme.DensityScale}
	group := func(items demoEmojiGroup, selected bool) w.Widget {
		cells := []w.Widget{}
		for i, glyph := range items.emojis {
			if float32(i+1)*scale(46) > width-scale(12) {
				break
			}
			frame := launcherGridFrame(LauncherGridResult{Selected: selected && i == 0}, grid)
			cells = append(cells, w.Container{Width: frame.Width, Height: frame.Height, Radius: frame.Radius, BorderColor: frame.BorderColor, BorderWidth: frame.BorderWidth, Color: frame.Fill, Surface: frame.Surface,
				Child: w.Align{Width: frame.Width, Height: frame.Height, Horizontal: .5, Vertical: .5, Child: w.Text{Value: glyph, Style: ui.TextStyle{Size: scale(26)}, Color: p.PreviewTheme.ResultTitle}},
			})
		}
		return w.Flex{Axis: w.Vertical, Gap: scale(4), Children: []w.Widget{
			w.Align{Height: scale(20), Vertical: .5, Child: w.Text{Value: items.title, Style: ui.TextStyle{Size: scale(c.ResultGroupFontSize), Weight: ui.FontWeightSemibold}, Color: p.PreviewTheme.ResultSubtitle}},
			w.Flex{Axis: w.Horizontal, Gap: scale(4), Children: cells},
		}}
	}
	return w.Container{Width: width, Padding: w.Insets{Left: scale(8)}, Child: w.Flex{Axis: w.Vertical, Gap: scale(8), Children: []w.Widget{
		group(first, true),
		group(second, false),
	}}}
}

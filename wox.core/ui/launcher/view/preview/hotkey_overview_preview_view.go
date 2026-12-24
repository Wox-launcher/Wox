package preview

import (
	"strconv"
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// HotkeyOverviewPreviewEntry keeps searchable key names independent of the displayed symbols.
type HotkeyOverviewPreviewEntry struct {
	RawShortcut string
	Labels      []string
	Action      string
	Detail      string
	Source      string
	Alias       bool
}

// HotkeyOverviewPreviewSection shows a shared source only for uniform groups.
type HotkeyOverviewPreviewSection struct {
	Title   string
	Source  string
	Entries []HotkeyOverviewPreviewEntry
}

// HotkeyOverview is the immutable result shared by the query summary and the preview.
type HotkeyOverview struct {
	Title    string
	Subtitle string
	Count    string
	Empty    string
	Sections []HotkeyOverviewPreviewSection
}

type HotkeyOverviewPreviewProps struct {
	HotkeyOverview
	ID     string
	Width  float32
	Height float32
	Window *woxui.Window
	Theme  woxcomponent.Theme
}

// HotkeyOverviewPreviewView keeps the preview shell as the only enclosing surface.
func HotkeyOverviewPreviewView(props HotkeyOverviewPreviewProps) woxwidget.Widget {
	s := props.Theme.Controls.Scaled
	if len(props.Sections) == 0 {
		return woxwidget.Semantics{
			AutomationID: "preview.hotkeys.empty", Role: woxui.AccessibilityRoleText, Label: props.Empty, ReadOnly: true,
			Child: woxwidget.Align{Width: props.Width, Height: props.Height, Horizontal: 0.5, Vertical: 0.5,
				Child: woxwidget.TextBlock{Value: props.Empty, Centered: true, MinLineHeight: s(20),
					Style: woxui.TextStyle{Size: s(woxcomponent.ListEmptyFontSize)}, Color: props.Theme.PreviewPropertyTitle}},
		}
	}

	// The scrollbar gutter doubles as the right inset, keeping keys clear of the thumb.
	pad := s(16)
	scroll := woxcomponent.ScrollViewProps{
		Key: woxwidget.Key("hotkey-overview-scroll-" + props.ID), Width: max(0, props.Width-pad), Height: max(0, props.Height-2*pad),
		Theme: props.Theme.Controls, ThumbColor: props.Theme.PreviewPropertyTitle, ReserveScrollbarSpace: true,
	}
	width := scroll.ContentViewportWidth()
	groups := make([]woxwidget.Widget, 0, len(props.Sections))
	for index, section := range props.Sections {
		id := "preview.hotkeys." + strconv.Itoa(index)
		title := hotkeyOverviewLabel(section.Title, section.Source, woxui.TextStyle{
			Size: s(woxcomponent.ResultGroupFontSize), Weight: woxui.FontWeightSemibold,
		}, props.Theme.PreviewPropertyTitle, props.Theme)
		header := woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(12),
			Children: []woxwidget.Widget{
				woxwidget.Constrained{MaxWidth: max(0, width-s(12)), Child: title},
				woxwidget.Expanded{Child: woxwidget.Container{Height: 1, Color: props.Theme.PreviewSplit}},
			}}
		rows := make([]woxwidget.Widget, 0, len(section.Entries)+1)
		rows = append(rows, woxwidget.Container{Padding: woxwidget.Insets{Bottom: s(4)}, Child: header})
		for i, entry := range section.Entries {
			rows = append(rows, woxwidget.Semantics{
				AutomationID: id + "." + strconv.Itoa(i), Role: woxui.AccessibilityRoleListItem, ReadOnly: true,
				Label: entry.Action, Value: strings.Join(entry.Labels, " "), Description: strings.TrimSpace(entry.Source + " " + entry.Detail),
				Child: hotkeyOverviewEntryRow(props, entry, section.Source == "", width),
			})
		}
		groups = append(groups, woxwidget.Semantics{
			AutomationID: id, Role: woxui.AccessibilityRoleGroup, Label: section.Title, ReadOnly: true,
			Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: rows},
		})
	}
	scroll.Content = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(16), Children: groups}
	return woxwidget.Semantics{
		AutomationID: "preview.hotkeys", Role: woxui.AccessibilityRoleGroup, ReadOnly: true,
		Label: props.Title, Description: props.Subtitle, Value: props.Count,
		Child: woxwidget.Container{Width: props.Width, Height: props.Height,
			Padding: woxwidget.Insets{Left: pad, Top: pad, Bottom: pad}, Child: woxcomponent.WoxScrollView(scroll)},
	}
}

// hotkeyOverviewLabel lets the secondary source yield space to a long translated action.
func hotkeyOverviewLabel(value, source string, style woxui.TextStyle, color woxui.Color, theme woxcomponent.Theme) woxwidget.Widget {
	s := theme.Controls.Scaled
	label := woxwidget.TextBlock{Value: value, Style: style, Color: color, MinLineHeight: s(20), AlignmentY: 0.5, ShrinkWrap: true}
	if source == "" {
		return label
	}
	return woxwidget.Wrap{Gap: s(8), Children: []woxwidget.Widget{
		label,
		woxwidget.TextBlock{Value: "·  " + source, Style: woxui.TextStyle{Size: s(woxcomponent.TailFontSize)},
			Color: theme.PreviewPropertyTitle, MinLineHeight: s(20), AlignmentY: 0.5, ShrinkWrap: true},
	}}
}

// hotkeyOverviewEntryRow grows for wrapped content and keeps each shortcut intact when space permits.
func hotkeyOverviewEntryRow(props HotkeyOverviewPreviewProps, entry HotkeyOverviewPreviewEntry, showSource bool, width float32) woxwidget.Widget {
	theme := props.Theme
	s := theme.Controls.Scaled
	source := ""
	if showSource {
		source = entry.Source
	}
	title := hotkeyOverviewLabel(entry.Action, source, woxui.TextStyle{
		Size: s(woxcomponent.ResultTitleFontSize), Weight: woxcomponent.ResultTitleFontWeight,
	}, theme.PreviewText, theme)
	var action woxwidget.Widget = title
	if entry.Detail != "" {
		action = woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
			title, woxwidget.TextBlock{Value: entry.Detail, MinLineHeight: s(16), AlignmentY: 0.5,
				Style: woxui.TextStyle{Size: s(woxcomponent.ResultSubtitleFontSize)}, Color: theme.PreviewPropertyTitle},
		}}
	}

	var shortcut woxwidget.Widget
	var chordWidth float32
	if entry.Alias {
		// Query aliases are typed as text, even if they happen to be named "Cmd" or "Enter".
		shortcut = woxwidget.Constrained{MaxWidth: width / 3, Child: woxwidget.TextBlock{
			Value: entry.RawShortcut, Style: woxui.TextStyle{Size: s(woxcomponent.PreviewCodeFontSize), Family: woxui.FontFamilyMonospace},
			Color: theme.PreviewText, MinLineHeight: s(20), AlignmentY: 0.5, ShrinkWrap: true,
		}}
	} else {
		shortcut, chordWidth = woxcomponent.WoxHotkey(woxcomponent.HotkeyProps{
			Labels: entry.Labels, Window: props.Window, Theme: &theme, Compact: true, PlatformSymbols: true,
			DensityScale: theme.Controls.DensityScale, Foreground: theme.PreviewText,
			Background: previewColorWithOpacity(theme.PreviewText, 0.06), Border: previewColorWithOpacity(theme.PreviewText, 0.18),
		})
	}
	row := woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: s(12),
		Children: []woxwidget.Widget{woxwidget.Expanded{Child: action}, shortcut}}
	if chordWidth > 0 && width-chordWidth-s(12) < s(120) {
		// Keep a readable action column on small panes without introducing nested horizontal scrolling.
		if chordWidth > width {
			shortcut = woxwidget.TextBlock{Value: strings.Join(entry.Labels, " + "), MinLineHeight: s(16),
				Style: woxui.TextStyle{Size: s(woxcomponent.TailFontSize)}, Color: theme.PreviewText}
		}
		row = woxwidget.Flex{Axis: woxwidget.Vertical, Gap: s(4), Children: []woxwidget.Widget{action, shortcut}}
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Top: s(6), Bottom: s(6)}, Child: row}
}

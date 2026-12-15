package preview

import (
	"fmt"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// ShellOutputToolbarProps supplies the status/help line, find bar, and fullscreen button below the Ghostty grid.
type ShellOutputToolbarProps struct {
	Width, RowHeight, SearchHeight         float32
	Theme                                  woxcomponent.Theme
	Window                                 *woxui.Window
	SessionID, Status, StatusLabel         string
	ReopenLabel                            string
	SearchHotkey, FullscreenHotkey         string
	SearchEditing                          woxui.TextEditingState
	SearchOpen, CaseSensitive, Fullscreen  bool
	HideActions                            bool
	MatchCount, MatchIndex                 int
	OnReopen                               func()
	OnOpenSearch, OnCloseSearch            func()
	OnToggleFullscreen, OnToggleSearchCase func()
	OnSetSearch                            func(string) error
	OnSearchChanged                        func(string)
	OnSearchKey                            func(woxui.KeyEvent) bool
	OnMoveSearch                           func(int)
	OnTagHover                             func(bool, string, woxui.Rect)
}

// TerminalSearchInputKey keeps controller focus routing aligned with the retained search field.
func TerminalSearchInputKey(sessionID string) woxwidget.Key {
	return woxwidget.Key("terminal-search-input-" + sessionID)
}

// ShellOutputToolbar keeps status/help and Find/Fullscreen actions below the Ghostty grid.
func ShellOutputToolbar(p ShellOutputToolbarProps) woxwidget.Widget {
	if p.RowHeight <= 0 {
		if p.SearchOpen {
			return shellOutputSearchBar(p, p.SearchHeight)
		}
		return nil
	}
	size := p.Theme.Controls.Scaled(28)
	button := func(id, label, hotkey string, icon woxwidget.Widget, action func()) woxwidget.Widget {
		return woxwidget.Align{Width: size, Height: p.RowHeight, Vertical: 0.5, Child: woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: id + p.SessionID, Label: label, Icon: icon, Width: size, Height: size, Radius: size / 2,
			HoverBackground: previewColorWithOpacity(p.Theme.PreviewText, 0.1), FocusRingColor: p.Theme.Cursor, OnTap: action,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if p.OnTagHover != nil {
					p.OnTagHover(inside, hotkey, bounds)
				}
			},
		})}
	}
	var left woxwidget.Widget = woxwidget.Semantics{
		AutomationID: "launcher.preview.terminal.status", Role: woxui.AccessibilityRoleText, Label: p.StatusLabel,
		Value: p.Status, LiveRegion: woxui.AccessibilityLiveRegionPolite,
		Child: woxwidget.TextBlock{
			Value: p.StatusLabel, Height: p.RowHeight, LineHeight: p.RowHeight, MaxLines: 1, HardEllipsis: true, AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: p.Theme.Controls.Scaled(woxcomponent.ResultSubtitleFontSize)}, Color: p.Theme.Controls.TextSecondary,
		},
	}
	if p.ReopenLabel != "" && p.OnReopen != nil {
		reopen := woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: "shell-interactive-open", Label: p.ReopenLabel, Variant: woxcomponent.ButtonOutlinedSurface,
			Theme: p.Theme.Controls, OnTap: p.OnReopen,
		})
		left = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: 8, CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{reopen, woxwidget.Expanded{Child: left}}}
	}
	var rowChildren []woxwidget.StackChild
	if p.HideActions {
		rowChildren = []woxwidget.StackChild{{StretchWidth: true, Child: left}}
	} else {
		glyphSize := p.Theme.Controls.Scaled(18)
		rowChildren = []woxwidget.StackChild{
			{Right: 2 * size, StretchWidth: true, Child: left},
			{Right: size, AnchorRight: true, Child: button("terminal-search-open-", "Find", p.SearchHotkey, woxcomponent.SearchGlyph(glyphSize, p.Theme.PreviewText), p.OnOpenSearch)},
			{AnchorRight: true, Child: button("terminal-fullscreen-", "Toggle fullscreen", p.FullscreenHotkey, woxcomponent.FullscreenGlyph(glyphSize, p.Theme.PreviewText, p.Fullscreen), p.OnToggleFullscreen)},
		}
	}
	row := woxwidget.Stack{Width: p.Width, Height: p.RowHeight, Children: rowChildren}
	if !p.SearchOpen {
		return row
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{shellOutputSearchBar(p, p.SearchHeight), row}}
}

func shellOutputSearchBar(props ShellOutputToolbarProps, height float32) woxwidget.Widget {
	innerWidth := max(float32(0), props.Width-20)
	actionWidth := float32(32)
	countWidth := float32(46)
	gap := float32(5)
	inputWidth := max(float32(90), innerWidth-countWidth-actionWidth*4-gap*5)
	input := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: string(TerminalSearchInputKey(props.SessionID)), Label: "Find in terminal output", Width: inputWidth, Height: 34,
		Radius: 7, Padding: woxwidget.Insets{Left: 10, Top: 7, Right: 10, Bottom: 5}, Background: previewColorWithOpacity(props.Theme.Background, 0.2),
		BorderColor: props.Theme.PreviewSplit, BorderWidth: 1, FocusRingColor: props.Theme.Cursor, Value: props.SearchEditing.Text,
		Focused: true, Autofocus: true, MaxLines: 1, Window: props.Window, Theme: props.Theme.Controls,
		OnChanged: props.OnSearchChanged, OnSetValue: props.OnSetSearch, OnKey: props.OnSearchKey,
	})
	count := "0/0"
	if props.MatchCount > 0 {
		count = fmt.Sprintf("%d/%d", props.MatchIndex+1, props.MatchCount)
	}
	hoverBackground := previewColorWithOpacity(props.Theme.PreviewText, 0.1)
	button := func(id, label string, selected bool, icon woxwidget.Widget, action func()) woxwidget.Widget {
		background := woxui.Color{}
		if selected {
			background = props.Theme.SelectedBackground
		}
		return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
			ID: id + "-" + props.SessionID, Label: label, Icon: icon, Width: actionWidth, Height: 34, Radius: 17,
			Background: background, HoverBackground: hoverBackground, FocusRingColor: props.Theme.Cursor, OnTap: action,
		})
	}
	panel := woxwidget.Container{Width: props.Width, Height: 50, Radius: 8, Color: previewColorWithOpacity(props.Theme.PreviewText, 0.035), BorderColor: previewColorWithOpacity(props.Theme.PreviewSplit, 0.75), BorderWidth: 1, Padding: woxwidget.Insets{Left: 10, Top: 8, Right: 10, Bottom: 8}, Child: woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: []woxwidget.Widget{
		input,
		woxwidget.Semantics{AutomationID: "launcher.preview.terminal.search.match-count", Role: woxui.AccessibilityRoleText, Label: "Terminal search matches", Value: count, LiveRegion: woxui.AccessibilityLiveRegionPolite,
			Child: woxwidget.Container{Width: countWidth, Height: 34, Padding: woxwidget.Insets{Left: 5, Top: 10}, Child: woxwidget.Text{Value: count, Style: woxui.TextStyle{Size: 9, Weight: woxui.FontWeightSemibold}, Color: props.Theme.ResultSubtitle}}},
		button("terminal-search-previous", "Previous match", false, woxcomponent.ChevronGlyph(16, props.Theme.PreviewText, true), func() {
			if props.OnMoveSearch != nil {
				props.OnMoveSearch(-1)
			}
		}),
		button("terminal-search-next", "Next match", false, woxcomponent.ChevronGlyph(16, props.Theme.PreviewText, false), func() {
			if props.OnMoveSearch != nil {
				props.OnMoveSearch(1)
			}
		}),
		button("terminal-search-case", "Match case", props.CaseSensitive, woxwidget.Text{Value: "Aa", Style: woxui.TextStyle{Size: 10, Weight: woxui.FontWeightSemibold}, Color: props.Theme.PreviewText}, props.OnToggleSearchCase),
		button("terminal-search-close", "Close find", false, woxcomponent.CloseGlyph(16, props.Theme.PreviewText), props.OnCloseSearch),
	}}}
	return woxwidget.Container{Width: props.Width, Height: height, Padding: woxwidget.Insets{Bottom: 8}, Child: panel}
}

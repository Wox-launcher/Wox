package preview

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const shellToolbarControlSize = 28

// ShellOutputLabels describes the actions available in the current preview mode.
type ShellOutputLabels struct {
	Find, FindInOutput, Matches, NoMatches       string
	Previous, Next, MatchCase, Close, Fullscreen string
}

// ShellOutputToolbarProps supplies the status line and controls below the Ghostty grid.
type ShellOutputToolbarProps struct {
	Width                                  float32
	Theme                                  woxcomponent.Theme
	Window                                 *woxui.Window
	Labels                                 ShellOutputLabels
	SessionID, Status, StatusLabel         string
	ReopenLabel                            string
	SearchHotkey, FullscreenHotkey         string
	SearchText                             string
	SearchOpen, CaseSensitive, Fullscreen  bool
	ShowStatus, HideActions                bool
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

// ShellOutputToolbar returns the exact logical inset to reserve before resizing the PTY.
func ShellOutputToolbar(p ShellOutputToolbarProps) (woxwidget.Widget, float32) {
	if !p.ShowStatus && !p.SearchOpen {
		return nil, 0
	}
	scale := p.Theme.Controls.Scaled
	size, gap := scale(shellToolbarControlSize), scale(4)
	glyph := scale(18)
	var fullscreen woxwidget.Widget
	if !p.HideActions {
		fullscreen = p.button("terminal-fullscreen", p.Labels.Fullscreen, p.FullscreenHotkey,
			woxcomponent.FullscreenGlyph(glyph, p.Theme.PreviewText, p.Fullscreen), false, false, p.OnToggleFullscreen)
	}

	var height float32
	var children []woxwidget.StackChild
	if p.ShowStatus {
		height = size
		right := float32(0)
		if !p.SearchOpen && !p.HideActions {
			right = 2 * (size + gap)
		}
		children = append(children, woxwidget.StackChild{StretchWidth: true, Right: right, Child: p.statusRow(size)})
	}
	if p.SearchOpen {
		if p.ShowStatus {
			height += gap
		}
		search, searchHeight := p.searchBar(fullscreen)
		children = append(children, woxwidget.StackChild{Top: height, Child: search})
		height += searchHeight
	} else if !p.HideActions {
		find := p.button("terminal-search-open", p.Labels.FindInOutput, p.SearchHotkey, woxcomponent.SearchGlyph(glyph, p.Theme.PreviewText), false, false, p.OnOpenSearch)
		children = append(children, woxwidget.StackChild{AnchorRight: true, Right: size + gap, Child: find}, woxwidget.StackChild{AnchorRight: true, Child: fullscreen})
	}
	return woxwidget.Container{Width: p.Width, Height: height + 2*gap, Padding: woxwidget.Insets{Top: gap, Bottom: gap},
		Child: woxwidget.Stack{Width: p.Width, Height: height, Children: children}}, height + 2*gap
}

// statusRow keeps the recovery action visible when the localized hint needs to truncate.
func (p ShellOutputToolbarProps) statusRow(height float32) woxwidget.Widget {
	theme := p.Theme.Controls
	status := woxwidget.Semantics{
		AutomationID: "launcher.preview.terminal.status", Role: woxui.AccessibilityRoleText, Label: p.StatusLabel,
		Value: p.Status, LiveRegion: woxui.AccessibilityLiveRegionPolite,
		Child: woxwidget.TextBlock{
			Value: p.StatusLabel, Height: height, LineHeight: height, MaxLines: 1, HardEllipsis: true, AlignmentY: 0.5,
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.ToolbarFontSize)}, Color: theme.TextSecondary,
		},
	}
	if p.ReopenLabel == "" || p.OnReopen == nil {
		return status
	}
	reopen := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "shell-interactive-open", Label: p.ReopenLabel, Variant: woxcomponent.ButtonOutlinedSurface, Height: height, HardEllipsis: true,
		Theme: theme, OnTap: p.OnReopen,
	})
	return woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: theme.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{reopen, woxwidget.Expanded{Child: status}}}
}

// button uses one interaction frame for idle and find controls, including the fullscreen toggle.
func (p ShellOutputToolbarProps) button(id, label, hotkey string, icon woxwidget.Widget, selected, disabled bool, action func()) woxwidget.Widget {
	theme := p.Theme.Controls
	size := theme.Scaled(shellToolbarControlSize)
	tooltip := label
	if hotkey != "" {
		tooltip += "  " + hotkey
	}
	return woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{
		ID: id + "-" + p.SessionID, Label: label, Icon: icon, Width: size, Height: size, Radius: theme.Scaled(6),
		Selected: selected, SelectedBackground: theme.SelectionBackground, Disabled: disabled,
		HoverBackground: previewColorWithOpacity(p.Theme.PreviewText, 0.1), PressedBackground: previewColorWithOpacity(p.Theme.PreviewText, 0.16), FocusRingColor: theme.Focus, OnTap: action,
		OnHoverAt: func(inside bool, bounds woxui.Rect) {
			if p.OnTagHover != nil && !disabled {
				p.OnTagHover(inside, tooltip, bounds)
			}
		},
	})
}

// searchCount reserves the index's full digit count so navigation never moves the field or buttons.
func (p ShellOutputToolbarProps) searchCount(style woxui.TextStyle) (string, float32) {
	text := ""
	if strings.TrimSpace(p.SearchText) != "" {
		text = p.Labels.NoMatches
		if p.MatchCount > 0 {
			text = fmt.Sprintf("%d/%d", p.MatchIndex+1, p.MatchCount)
		}
	}
	digits := strings.Repeat("8", len(strconv.Itoa(p.MatchCount)))
	width := float32(0)
	for _, sample := range []string{p.Labels.NoMatches, digits + "/" + digits, text} {
		metrics, err := p.Window.MeasureText(sample, style)
		if err != nil {
			metrics.Size.Width = float32(utf8.RuneCountInString(sample)) * style.Size
		}
		width = max(width, metrics.Size.Width)
	}
	return text, float32(math.Ceil(float64(width))) + p.Theme.Controls.Scaled(16)
}

// searchBar keeps the same field and button identities across reflow to preserve IME and focus.
func (p ShellOutputToolbarProps) searchBar(fullscreen woxwidget.Widget) (woxwidget.Widget, float32) {
	theme := p.Theme.Controls
	scale := theme.Scaled
	size, gap := scale(shellToolbarControlSize), scale(4)
	style := woxui.TextStyle{Size: scale(woxcomponent.TailFontSize), Weight: woxui.FontWeightMedium}
	count, countWidth := p.searchCount(style)
	disabled := p.MatchCount == 0 || strings.TrimSpace(p.SearchText) == ""
	arrowColor, caseColor := p.Theme.PreviewText, p.Theme.PreviewText
	if disabled {
		arrowColor = previewColorWithOpacity(theme.Disabled, 0.45)
	}
	if p.CaseSensitive {
		caseColor = theme.SelectionText
	}
	actions := []woxwidget.Widget{
		p.button("terminal-search-previous", p.Labels.Previous, "Shift+Enter", woxcomponent.ChevronGlyph(scale(16), arrowColor, true), false, disabled, func() {
			if p.OnMoveSearch != nil {
				p.OnMoveSearch(-1)
			}
		}),
		p.button("terminal-search-next", p.Labels.Next, "Enter", woxcomponent.ChevronGlyph(scale(16), arrowColor, false), false, disabled, func() {
			if p.OnMoveSearch != nil {
				p.OnMoveSearch(1)
			}
		}),
		p.button("terminal-search-case", p.Labels.MatchCase, "", woxwidget.Text{Value: "Aa", Style: woxui.TextStyle{Size: scale(woxcomponent.ToolbarFontSize), Weight: woxui.FontWeightMedium}, Color: caseColor}, p.CaseSensitive, false, p.OnToggleSearchCase),
		p.button("terminal-search-close", p.Labels.Close, "Esc", woxcomponent.CloseGlyph(scale(16), p.Theme.PreviewText), false, false, p.OnCloseSearch),
	}
	if fullscreen != nil {
		actions = append(actions, fullscreen)
	}
	actionWidth := float32(len(actions))*(size+gap) - gap
	buttons := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: gap, Children: actions}
	if actionWidth > p.Width {
		buttons.Gap = 0
		for i, action := range actions {
			buttons.Children[i] = woxwidget.Expanded{Child: action}
		}
	}
	inputWidth := p.Width - countWidth - actionWidth - gap
	height := size
	countTop, countLeft := float32(0), inputWidth
	if inputWidth < scale(112) {
		height += size + gap
		inputWidth = p.Width
		countTop, countLeft = size+gap, 0
		// At large densities even the second line may only fit the buttons.
		if countWidth+actionWidth > p.Width {
			countWidth = min(countWidth, p.Width/2)
			inputWidth = p.Width - countWidth
			countTop, countLeft = 0, inputWidth
		} else {
			countWidth = p.Width - actionWidth
		}
	}
	input := woxcomponent.WoxTextField(woxcomponent.TextFieldProps{
		ID: string(TerminalSearchInputKey(p.SessionID)), Label: p.Labels.FindInOutput, Hint: p.Labels.Find,
		Width: inputWidth, Height: size, LineHeight: size - 2*gap, Radius: scale(6),
		Padding:    woxwidget.Insets{Left: scale(8), Right: scale(8), Top: gap, Bottom: gap},
		Background: previewColorWithOpacity(p.Theme.PreviewText, 0.05), BorderColor: previewColorWithOpacity(theme.Focus, 0.43), BorderWidth: 1,
		FocusRingColor: theme.Focus, Value: p.SearchText, Focused: true, Autofocus: true, MaxLines: 1, Window: p.Window, Theme: theme,
		OnChanged: p.OnSearchChanged, OnSetValue: p.OnSetSearch, OnKey: p.OnSearchKey,
	})
	counter := woxwidget.Semantics{AutomationID: "launcher.preview.terminal.search.match-count", Role: woxui.AccessibilityRoleText, Label: p.Labels.Matches, Value: count, LiveRegion: woxui.AccessibilityLiveRegionPolite,
		Child: woxwidget.TextBlock{Value: count, Width: countWidth, Height: size, LineHeight: size, AlignmentY: 0.5, Centered: countTop == 0, MaxLines: 1, HardEllipsis: true, Style: style, Color: theme.TextSecondary}}
	return woxwidget.Stack{Width: p.Width, Height: height, Children: []woxwidget.StackChild{
		{Child: input},
		{Top: countTop, Left: countLeft, Child: counter},
		{AnchorRight: true, AnchorBottom: true, Child: buttons},
	}}, height
}

package view

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// QueryShortcutProps presents one candidate with an editable, unregistered shortcut.
type QueryShortcutProps struct {
	ID, Label, Query, AddLabel, DismissLabel, Status, Hint string
	Labels                                                 []string
	Window                                                 *woxui.Window
	Icon, CloseIcon                                        *woxui.Image
	Recording, Busy, Blocked                               bool
	Record, Blur, Add, Dismiss                             func()
}

// QueryShortcutHintProps keeps the section action separate from each row's dismissal.
type QueryShortcutHintProps struct {
	Title, DisableLabel string
	Icon                *woxui.Image
	Width               float32
	Theme               woxcomponent.ControlTheme
	Rows                []QueryShortcutProps
	Busy                bool
	Disable             func()
}

// QueryShortcutHint groups optional shortcuts on a neutral settings surface.
func QueryShortcutHint(p QueryShortcutHintProps) woxwidget.Widget {
	t, width := p.Theme, p.Width
	inset := t.Scaled(12)
	actionTheme := t
	actionTheme.Text = t.TextSecondary
	disable := woxcomponent.WoxButton(woxcomponent.ButtonProps{
		ID: "query-shortcuts-disable", Label: p.DisableLabel, Variant: woxcomponent.ButtonText,
		Theme: actionTheme, Disabled: p.Busy, OnTap: p.Disable, Height: t.Scaled(32),
		FontSize: woxcomponent.SettingsHelpFontSize, Padding: woxwidget.Insets{Left: t.Scaled(8), Right: t.Scaled(8)},
	})
	title := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Image{Source: p.Icon, Width: t.Scaled(18), Height: t.Scaled(18)},
		woxwidget.Expanded{Child: woxwidget.TextBlock{Value: p.Title, Style: woxui.TextStyle{Size: t.Scaled(woxcomponent.SettingsLabelFontSize), Weight: woxui.FontWeightSemibold}, Color: t.Text, MinLineHeight: t.Scaled(18)}},
	}}
	var heading woxwidget.Widget = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxwidget.Expanded{Child: title}, disable,
	}}
	if width-2*inset < t.Scaled(420) {
		heading = woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
			title, woxwidget.Align{Width: width - 2*inset, Height: t.Scaled(32), Horizontal: 1, Child: disable},
		}}
	}
	children := []woxwidget.Widget{heading}
	for _, row := range p.Rows {
		children = append(children, queryShortcutRow(row, width-2*inset, t))
	}
	return woxwidget.Container{Width: width, Padding: woxwidget.Insets{Bottom: t.Scaled(woxcomponent.SettingsBlockGap)}, Child: woxwidget.Container{
		Width: width, Padding: woxwidget.Insets{Left: inset, Right: inset, Top: t.Scaled(8), Bottom: t.Scaled(8)}, Radius: t.Scaled(8), Color: t.InputBackground,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: t.Scaled(2), Children: children},
	}}
}

// Keep the query next to its name, allowing both to wrap above the actions in narrow panes.
func queryShortcutRow(p QueryShortcutProps, width float32, t woxcomponent.ControlTheme) woxwidget.Widget {
	recorder, _ := woxcomponent.WoxHotkeyRecorder(woxcomponent.HotkeyRecorderProps{
		ID: p.ID, Subtle: true, Labels: p.Labels, Focused: p.Recording, Disabled: p.Busy, Error: p.Status != "", Placeholder: p.Hint, Theme: t, Window: p.Window,
		OnFocusChange: func(focused bool) {
			if focused {
				p.Record()
			} else {
				p.Blur()
			}
		},
	})
	field := woxwidget.Semantics{Key: woxwidget.Key(p.ID), AutomationID: p.ID, Role: woxui.AccessibilityRoleButton, Label: p.Label, Description: p.Query, Value: strings.Join(p.Labels, " + "), Disabled: p.Busy,
		Actions: []woxui.AccessibilityAction{woxui.AccessibilityActionActivate}, OnAction: func(action woxui.AccessibilityAction, _ string) error {
			if action == woxui.AccessibilityActionActivate {
				p.Record()
			}
			return nil
		},
		Child: woxwidget.Gesture{ID: p.ID, OnTap: p.Record, Child: recorder}}
	actions := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
		woxcomponent.WoxButton(woxcomponent.ButtonProps{ID: p.ID + "-add", Label: p.AddLabel, FontSize: woxcomponent.ButtonFontSize, Height: t.Scaled(woxcomponent.SettingsControlHeight), Variant: woxcomponent.ButtonSecondary, Disabled: p.Busy || p.Blocked, OnTap: p.Add, Theme: t}),
		woxcomponent.WoxIconButton(woxcomponent.IconButtonProps{ID: p.ID + "-dismiss", Label: p.DismissLabel, Icon: woxwidget.Image{Source: p.CloseIcon, Width: t.Scaled(16), Height: t.Scaled(16)}, Width: t.Scaled(32), Height: t.Scaled(32), Disabled: p.Busy, HoverBackground: themeAlpha(t.Text, 25), FocusRingColor: t.Focus, OnTap: p.Dismiss}),
	}}
	var title woxwidget.Widget = woxwidget.Wrap{Gap: t.Scaled(8), Children: []woxwidget.Widget{
		woxwidget.TextBlock{Value: p.Label, ShrinkWrap: true, MinLineHeight: t.Scaled(18), Style: woxui.TextStyle{Size: t.Scaled(woxcomponent.SettingsLabelFontSize)}, Color: t.Text},
		woxwidget.TextBlock{Value: p.Query, ShrinkWrap: true, MinLineHeight: t.Scaled(18), Style: woxui.TextStyle{Size: t.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: t.TextSecondary},
	}}
	if p.Icon != nil {
		title = woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{
			woxwidget.Image{Source: p.Icon, Width: t.Scaled(18), Height: t.Scaled(18)}, woxwidget.Expanded{Child: title},
		}}
	}
	var children []woxwidget.Widget
	if width < t.Scaled(500) {
		children = []woxwidget.Widget{title, woxwidget.Wrap{Gap: t.Scaled(8), RunGap: t.Scaled(4), Children: []woxwidget.Widget{field, actions}}}
	} else {
		controls := woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(8), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{field, actions}}
		children = []woxwidget.Widget{woxwidget.Flex{Axis: woxwidget.Horizontal, Gap: t.Scaled(12), CrossAxisAlignment: woxwidget.CrossAxisCenter, Children: []woxwidget.Widget{woxwidget.Expanded{Child: title}, controls}}}
	}
	if p.Status != "" {
		children = append(children, woxwidget.TextBlock{Value: p.Status, Width: width, Style: woxui.TextStyle{Size: t.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: t.Error, MinLineHeight: t.Scaled(16)})
	}
	return woxwidget.Keyed{Key: woxwidget.Key(p.ID + "-row"), Child: woxwidget.Container{Width: width, Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: t.Scaled(4), Children: children}}}
}

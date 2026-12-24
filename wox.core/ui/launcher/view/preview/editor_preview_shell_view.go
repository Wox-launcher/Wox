package preview

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const editorPreviewFooterHeight = float32(48)

// QueryFormPreviewProps describes a full-width launcher form for resolving a blocked query.
type QueryFormPreviewProps struct {
	ID             string
	Width          float32
	Height         float32
	Theme          woxcomponent.Theme
	FatalError     string
	Title          string
	Message        string
	EmptyMessage   string
	Error          string
	SaveLabel      string
	SaveHotkey     string
	SaveDisabled   bool
	Rows           []woxwidget.Widget
	KeepVisibleKey woxwidget.Key
	OnSubmit       func()
	OnOpenLink     func(string)
	Window         *woxui.Window
}

func (props QueryFormPreviewProps) padding() woxwidget.Insets {
	scale := props.Theme.Controls.Scaled
	return woxwidget.Insets{Left: scale(20), Right: scale(20), Top: scale(16), Bottom: scale(8)}
}

// ContentWidth keeps the Markdown wrap width and input frames aligned with the viewport.
func (props QueryFormPreviewProps) ContentWidth() float32 {
	padding := props.padding()
	return max(0, props.Width-padding.Left-padding.Right)
}

// body keeps even a long plugin-provided introduction reachable in short windows.
func (props QueryFormPreviewProps) body() woxwidget.Widget {
	theme := props.Theme.Controls
	width := props.ContentWidth()
	header := []woxwidget.Widget{woxwidget.TextBlock{
		Value: props.Title, Width: width, MinLineHeight: theme.Scaled(24), AlignmentY: 0.5,
		Style: woxui.TextStyle{Size: theme.Scaled(16), Weight: woxui.FontWeightSemibold}, Color: theme.BodyText,
	}}
	if strings.TrimSpace(props.Message) != "" {
		header = append(header, woxwidget.Constrained{MinHeight: theme.Scaled(20),
			Child: woxcomponent.WoxFormHelp(props.ID+"-message", props.Message, width, theme, props.Window, props.OnOpenLink)})
	}
	rows := []woxwidget.Widget{woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(4), Children: header}}
	if len(props.Rows) == 0 {
		rows = append(rows, woxwidget.TextBlock{Value: props.EmptyMessage, Width: width, MinLineHeight: theme.Scaled(18),
			Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: theme.TextSecondary})
	}
	return woxwidget.Flex{Axis: woxwidget.Vertical, Gap: theme.Scaled(12), Children: append(rows, props.Rows...)}
}

// PreferredHeight measures at the final logical width. Reserve one feedback line so
// a validation failure can appear without moving the window or its save action.
func (props QueryFormPreviewProps) PreferredHeight() float32 {
	padding := props.padding()
	body := woxwidget.MeasureStateless(props.Window, props.body(), props.ContentWidth())
	height := padding.Top + body.Height + props.Theme.Controls.Scaled(32) + padding.Bottom
	if props.OnSubmit != nil {
		height += props.Theme.Controls.Scaled(editorPreviewFooterHeight)
	}
	return height
}

// QueryFormPreviewView only needs an inline action when the launcher toolbar is hidden.
func QueryFormPreviewView(props QueryFormPreviewProps) woxwidget.Widget {
	if props.FatalError != "" {
		return PreviewError(props.FatalError, props.Width, props.Height, props.Theme)
	}
	theme := props.Theme.Controls
	padding := props.padding()
	width := props.ContentWidth()
	height := props.Height - padding.Top - padding.Bottom
	var footer, feedback float32
	if props.OnSubmit != nil {
		footer = theme.Scaled(editorPreviewFooterHeight)
	}
	if strings.TrimSpace(props.Error) != "" {
		feedback = theme.Scaled(30)
	}
	scrollID := props.ID + "-scroll"
	children := []woxwidget.Widget{woxwidget.ScrollView{
		Key: woxwidget.Key(scrollID), ID: scrollID, Width: width, Height: max(1, height-footer-feedback),
		KeepVisibleKey: props.KeepVisibleKey, Child: props.body(),
	}}
	if feedback > 0 {
		children = append(children, woxwidget.Container{Width: width, Height: feedback, Padding: woxwidget.Insets{Top: theme.Scaled(7)}, Child: woxwidget.Semantics{
			AutomationID: props.ID + "-error", Role: woxui.AccessibilityRoleText, Label: props.Error, Value: props.Error,
			LiveRegion: woxui.AccessibilityLiveRegionPolite,
			Child:      woxwidget.Text{Value: props.Error, Style: woxui.TextStyle{Size: theme.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.ErrorText},
		}})
	}
	if footer > 0 {
		save := woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: props.ID + "-save", Label: props.SaveLabel, Hotkey: props.SaveHotkey,
			Variant: woxcomponent.ButtonPrimary, Disabled: props.SaveDisabled || len(props.Rows) == 0,
			FontSize: woxcomponent.ButtonFontSize, Height: theme.Scaled(woxcomponent.SettingsControlHeight),
			OnTap: props.OnSubmit, Theme: theme,
		})
		children = append(children, woxwidget.Align{Width: width, Height: footer, Horizontal: 1, Vertical: 0.5, Child: save})
	}
	return woxwidget.Container{Width: props.Width, Height: props.Height, Padding: padding,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children}}
}

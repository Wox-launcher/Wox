package preview

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// RequirementPreviewProps contains the prepared form rows and actions for a requirement preview.
type RequirementPreviewProps struct {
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
	Saving         bool
	Rows           []woxwidget.Widget
	KeepVisibleKey woxwidget.Key
	OnSubmit       func()
	OnOpenLink     func(string)
	Window         *woxui.Window
}

func (props RequirementPreviewProps) padding() woxwidget.Insets {
	scale := props.Theme.Controls.Scaled
	return woxwidget.Insets{Left: scale(20), Right: scale(20), Top: scale(16), Bottom: scale(8)}
}

// ContentWidth keeps the Markdown wrap width and input frames aligned with the viewport.
func (props RequirementPreviewProps) ContentWidth() float32 {
	padding := props.padding()
	return max(0, props.Width-padding.Left-padding.Right)
}

// body keeps even a long plugin-provided introduction reachable in short windows.
func (props RequirementPreviewProps) body() woxwidget.Widget {
	theme := props.Theme.Controls
	width := props.ContentWidth()
	header := []woxwidget.Widget{woxwidget.TextBlock{
		Value: props.Title, Width: width, MinLineHeight: theme.Scaled(24), AlignmentY: 0.5,
		Style: woxui.TextStyle{Size: theme.Scaled(16), Weight: woxui.FontWeightSemibold}, Color: theme.BodyText,
	}}
	if strings.TrimSpace(props.Message) != "" {
		header = append(header, woxwidget.Constrained{MinHeight: theme.Scaled(20),
			Child: woxcomponent.WoxFormHelp("requirement-form-message", props.Message, width, theme, props.Window, props.OnOpenLink)})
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
func (props RequirementPreviewProps) PreferredHeight() float32 {
	padding := props.padding()
	body := woxwidget.MeasureStateless(props.Window, props.body(), props.ContentWidth())
	return padding.Top + body.Height + props.Theme.Controls.Scaled(32) + props.Theme.Controls.Scaled(editorPreviewFooterHeight) + padding.Bottom
}

// RequirementPreviewView pins the primary action outside the scrollable instructions and fields.
func RequirementPreviewView(props RequirementPreviewProps) woxwidget.Widget {
	if props.FatalError != "" {
		return previewError(props.FatalError, props.Width, props.Height, props.Theme)
	}
	theme := props.Theme.Controls
	return editorPreviewShell(editorPreviewShellProps{
		Width: props.Width, Height: props.Height, Padding: props.padding(), Theme: props.Theme,
		Body: props.body(), MinimumBodyHeight: 1,
		ScrollID: "requirement-form-scroll", KeepVisibleKey: props.KeepVisibleKey,
		Error: props.Error, ShowError: strings.TrimSpace(props.Error) != "",
		SaveButton: woxcomponent.ButtonProps{
			ID: "requirement-form-save", Label: props.SaveLabel, Hotkey: props.SaveHotkey,
			Variant: woxcomponent.ButtonPrimary, Disabled: props.Saving || len(props.Rows) == 0,
			FontSize: woxcomponent.ButtonFontSize, Height: theme.Scaled(woxcomponent.SettingsControlHeight),
			OnTap: props.OnSubmit, Theme: theme,
		},
	})
}

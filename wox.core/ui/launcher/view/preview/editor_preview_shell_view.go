package preview

import (
	"strings"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const editorPreviewFooterHeight = float32(48)

// editorPreviewShellProps contains the shared scrolling, error, and save-footer state for preview editors.
type editorPreviewShellProps struct {
	Width             float32
	Height            float32
	Padding           woxwidget.Insets
	Theme             woxcomponent.Theme
	BeforeBody        []woxwidget.Widget
	BeforeBodyHeight  float32
	MinimumBodyHeight float32
	Body              woxwidget.Widget
	ScrollID          string
	KeepVisibleKey    woxwidget.Key
	Error             string
	ShowError         bool
	SaveButton        woxcomponent.ButtonProps
}

// editorPreviewShell builds the common viewport, error line, and trailing save action.
func editorPreviewShell(props editorPreviewShellProps) woxwidget.Widget {
	footerHeight := props.Theme.Controls.Scaled(editorPreviewFooterHeight)
	innerWidth := max(float32(0), props.Width-props.Padding.Left-props.Padding.Right)
	innerHeight := max(float32(0), props.Height-props.Padding.Top-props.Padding.Bottom)
	errorHeight := float32(0)
	if props.ShowError {
		errorHeight = props.Theme.Controls.Scaled(30)
	}
	bodyHeight := max(props.MinimumBodyHeight, innerHeight-props.BeforeBodyHeight-footerHeight-errorHeight)
	body := woxwidget.ScrollView{
		Key: woxwidget.Key(props.ScrollID), ID: props.ScrollID, Width: innerWidth, Height: bodyHeight,
		KeepVisibleKey: props.KeepVisibleKey, Child: props.Body,
	}
	button := woxcomponent.WoxButton(props.SaveButton)
	footer := woxwidget.Align{Width: innerWidth, Height: footerHeight, Horizontal: 1, Vertical: 0.5, Child: button}
	children := make([]woxwidget.Widget, 0, len(props.BeforeBody)+3)
	children = append(children, props.BeforeBody...)
	children = append(children, body)
	if props.ShowError {
		children = append(children, woxwidget.Container{Width: innerWidth, Height: errorHeight, Padding: woxwidget.Insets{Top: 7}, Child: woxwidget.Semantics{
			AutomationID: editorPreviewErrorID(props.ScrollID), Role: woxui.AccessibilityRoleText, Label: props.Error, Value: props.Error,
			LiveRegion: woxui.AccessibilityLiveRegionPolite,
			Child:      woxwidget.Text{Value: props.Error, Style: woxui.TextStyle{Size: props.Theme.Controls.Scaled(woxcomponent.SettingsHelpFontSize)}, Color: props.Theme.ErrorText},
		}})
	}
	children = append(children, footer)
	return woxwidget.Container{
		Width: props.Width, Height: props.Height, Padding: props.Padding,
		Child: woxwidget.Flex{Axis: woxwidget.Vertical, Children: children},
	}
}

// editorPreviewErrorID derives the validation-error automation ID from the preview scroll surface.
func editorPreviewErrorID(scrollID string) string {
	if strings.TrimSpace(scrollID) == "" {
		return "editor-preview-error"
	}
	return strings.TrimSuffix(scrollID, "-scroll") + "-error"
}

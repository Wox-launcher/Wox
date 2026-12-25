package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// AboutLink contains one action shown on the About page.
type AboutLink struct {
	ID    string
	Label string
	Icon  *woxui.Image
	OnTap func()
}

// AboutSettingsProps contains the About branding, running version, and actions.
type AboutSettingsProps struct {
	Width        float32
	Height       float32
	AppIcon      *woxui.Image
	Version      string
	VersionLabel string
	Description  string
	Status       string
	Links        []AboutLink
	Licenses     AboutLink
	Theme        woxcomponent.ControlTheme
}

// AboutSettingsView centers the brand and actions together while keeping long translations scrollable.
func AboutSettingsView(props AboutSettingsProps) woxwidget.Widget {
	t := props.Theme
	contentWidth := SettingsPageContentWidth(props.Width)
	gap := t.Scaled(woxcomponent.SettingsContentGap)
	controlHeight := t.Scaled(woxcomponent.SettingsControlHeight)
	links := make([]woxwidget.Widget, 0, len(props.Links))
	for _, link := range props.Links {
		links = append(links, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: link.ID, Label: link.Label, Icon: link.Icon, IconSize: t.Scaled(16), IconGap: gap, Height: controlHeight,
			FontSize: woxcomponent.SettingsControlFontSize, Variant: woxcomponent.ButtonSecondary, OnTap: link.OnTap, Theme: t,
		}))
	}

	content := []woxwidget.Widget{
		aboutBrand(props),
		woxwidget.TextBlock{Value: props.Description, Width: contentWidth, Centered: true, MinLineHeight: t.Scaled(20), Style: woxui.TextStyle{Size: t.Scaled(14)}, Color: t.TextSecondary},
		woxwidget.Wrap{Gap: gap, RunGap: gap, CenterRuns: true, Children: links},
	}
	if link := props.Licenses; link.ID != "" {
		content = append(content, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID: link.ID, Label: link.Label, Icon: link.Icon, IconSize: t.Scaled(16), IconGap: gap, Height: controlHeight,
			FontSize: woxcomponent.SettingsControlFontSize, Variant: woxcomponent.ButtonText, Paint: &woxcomponent.ControlPaint{Foreground: &t.TextSecondary}, OnTap: link.OnTap, Theme: t,
		}))
	}
	if props.Status != "" {
		content = append(content, woxwidget.TextBlock{Value: props.Status, Width: contentWidth, Centered: true, Style: woxui.TextStyle{Size: t.Scaled(12)}, Color: t.Error})
	}
	viewport := settingsPageViewportHeight(props.Height)
	return SettingsPage(SettingsPageProps{ID: "about-settings", Width: props.Width, Height: props.Height, Theme: t, Children: []woxwidget.Widget{
		woxwidget.Align{Width: contentWidth, MinHeight: viewport, Horizontal: .5, Vertical: .38, Child: woxwidget.Flex{
			Axis: woxwidget.Vertical, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: t.Scaled(woxcomponent.SettingsBlockGap), Children: content,
		}},
	}})
}

// Keep loading and unavailable version labels out of the clipboard.
func aboutBrand(props AboutSettingsProps) woxwidget.Widget {
	t := props.Theme
	size := t.Scaled(64)
	var logo woxwidget.Widget = woxwidget.Image{Source: props.AppIcon, Width: size, Height: size}
	if props.AppIcon == nil {
		logo = woxwidget.Container{Width: size, Height: size, Radius: t.Scaled(14), Color: woxui.Color{R: 255, G: 255, B: 255, A: 255},
			Child: woxwidget.Align{Horizontal: .5, Vertical: .5, Child: woxwidget.Text{Value: "W", Style: woxui.TextStyle{Size: t.Scaled(36), Weight: woxui.FontWeightSemibold}, Color: woxui.Color{A: 255}}}}
	}
	var version woxwidget.Widget = woxwidget.TextBlock{Value: props.VersionLabel, ShrinkWrap: true, MaxLines: 1, Height: t.Scaled(24), AlignmentY: .5, Style: woxui.TextStyle{Size: t.Scaled(woxcomponent.SettingsControlFontSize)}, Color: t.TextSecondary}
	if props.Version != "" {
		version = woxcomponent.WoxCopyButton(woxcomponent.CopyButtonProps{
			ID: "about-copy-version", Label: props.VersionLabel, Text: props.Version, Size: t.Scaled(24), Theme: t,
		})
	}
	return woxwidget.Flex{Axis: woxwidget.Horizontal, CrossAxisAlignment: woxwidget.CrossAxisCenter, Gap: t.Scaled(16), Children: []woxwidget.Widget{
		logo,
		woxwidget.Constrained{MaxWidth: max(float32(1), SettingsPageContentWidth(props.Width)-size-t.Scaled(16)), Child: woxwidget.Flex{Axis: woxwidget.Vertical, Gap: t.Scaled(woxcomponent.SettingsDescriptionGap), Children: []woxwidget.Widget{
			woxwidget.Text{Value: "Wox", Style: woxui.TextStyle{Size: t.Scaled(24), Weight: woxui.FontWeightSemibold}, Color: t.Text},
			version,
		}}},
	}}
}

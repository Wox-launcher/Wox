package preview

import (
	"math"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// PluginDetailStatistic represents one count badge (stars or downloads) beside the author.
type PluginDetailStatistic struct {
	ID      string
	Value   string
	Icon    *woxui.Image
	OnHover func(bool, woxui.Rect)
}

// PluginDetailPreviewProps contains resolved resources for a plugin store preview.
type PluginDetailPreviewProps struct {
	Width            float32
	Height           float32
	DensityScale     float32
	Theme            woxcomponent.Theme
	Name             string
	Description      string
	Author           string
	Version          string
	Statistics       []PluginDetailStatistic
	Runtime          string
	RuntimeIcon      *woxui.Image
	OnRuntimeHover   func(bool, woxui.Rect)
	WidgetsIcon      *woxui.Image
	OnWidgetsHover   func(bool, woxui.Rect)
	SandboxedIcon    *woxui.Image
	OnSandboxedHover func(bool, woxui.Rect)
	WebsiteLabel     string
	WebsiteIcon      *woxui.Image
	OnWebsite        func()
	Icon             *woxui.Image
	HasIcon          bool
	Screenshot       woxwidget.Widget
}

func pluginDetailScaled(scale, base float32) float32 {
	if scale <= 0 {
		return base
	}
	return float32(math.Round(float64(base * scale)))
}

// PluginDetailPreviewHeaderHeight returns the header height so both the view and
// controller reserve identical space above the optional screenshot.
func PluginDetailPreviewHeaderHeight(width, height, densityScale float32, hasBadges bool) float32 {
	s := func(base float32) float32 { return pluginDetailScaled(densityScale, base) }
	if hasBadges && width < s(450) {
		return min(height, s(136))
	}
	return min(height, s(108))
}

// PluginDetailPreviewScreenshotGap returns the vertical gap between header and screenshot.
func PluginDetailPreviewScreenshotGap(densityScale float32) float32 {
	return pluginDetailScaled(densityScale, 8)
}

// PluginDetailPreviewMinScreenshotSpace returns the minimum remaining height required to show a screenshot.
func PluginDetailPreviewMinScreenshotSpace(densityScale float32) float32 {
	return pluginDetailScaled(densityScale, 20)
}

// PluginDetailPreviewView builds plugin metadata, badges, and its optional first screenshot.
func PluginDetailPreviewView(props PluginDetailPreviewProps) woxwidget.Widget {
	s := func(base float32) float32 { return pluginDetailScaled(props.DensityScale, base) }
	chips := pluginDetailBadges(props, s)
	hasBadges := len(chips) > 0
	headerHeight := PluginDetailPreviewHeaderHeight(props.Width, props.Height, props.DensityScale, hasBadges)

	iconSize := s(36)
	iconGap := s(10)
	textIndent := float32(0)
	var icon woxwidget.Widget
	if props.HasIcon {
		textIndent = iconSize + iconGap
		if props.Icon != nil {
			icon = woxwidget.Image{Source: props.Icon, Width: iconSize, Height: iconSize, Fit: woxwidget.ImageFitContain}
		} else {
			icon = woxwidget.Container{Width: iconSize, Height: iconSize, Radius: 7, Color: props.Theme.Background}
		}
	}

	titleChildren := []woxwidget.Widget{
		woxwidget.Flexible{Child: woxwidget.TextBlock{
			Value:      props.Name,
			MaxLines:   1,
			ShrinkWrap: true,
			Style:      woxui.TextStyle{Size: s(18), Weight: woxui.FontWeightSemibold},
			Color:      props.Theme.PreviewText,
		}},
	}
	if props.Version != "" {
		titleChildren = append(titleChildren, woxwidget.Text{
			Value: props.Version,
			Style: woxui.TextStyle{Size: s(12)},
			Color: props.Theme.ResultSubtitle,
		})
	}
	titleRow := woxwidget.Keyed{
		Key: woxwidget.Key("plugin-preview-title"),
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                s(8),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           titleChildren,
		},
	}

	authorChildren := make([]woxwidget.Widget, 0, 1+len(props.Statistics))
	if props.Author != "" {
		authorChildren = append(authorChildren, woxwidget.Flexible{Child: woxwidget.TextBlock{
			Value:      props.Author,
			MaxLines:   1,
			ShrinkWrap: true,
			Style:      woxui.TextStyle{Size: s(12)},
			Color:      props.Theme.ResultSubtitle,
		}})
	}
	for _, stat := range props.Statistics {
		statChildren := make([]woxwidget.Widget, 0, 2)
		if stat.Icon != nil {
			statChildren = append(statChildren, woxwidget.Image{
				Source: stat.Icon,
				Width:  s(13),
				Height: s(13),
				Fit:    woxwidget.ImageFitContain,
			})
		}
		statChildren = append(statChildren, woxwidget.Text{
			Value: stat.Value,
			Style: woxui.TextStyle{Size: s(12)},
			Color: props.Theme.ResultSubtitle,
		})
		authorChildren = append(authorChildren, woxwidget.Keyed{
			Key: woxwidget.Key("plugin-preview-stat-" + stat.ID),
			Child: woxwidget.Gesture{
				ID:        "plugin-preview-stat-" + stat.ID,
				OnHoverAt: stat.OnHover,
				Child: woxwidget.Flex{
					Axis:               woxwidget.Horizontal,
					Gap:                s(4),
					CrossAxisAlignment: woxwidget.CrossAxisCenter,
					Children:           statChildren,
				},
			},
		})
	}

	inlineBadges := hasBadges && props.Width >= s(450)
	badgesRow := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		Gap:                s(4),
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children:           chips,
	}

	identityLines := []woxwidget.Widget{titleRow}
	var authorStatsFlex woxwidget.Widget
	if len(authorChildren) > 0 {
		authorStatsFlex = woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                s(10),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           authorChildren,
		}
	}
	if inlineBadges {
		if authorStatsFlex != nil {
			identityLines = append(identityLines, woxwidget.Flex{
				Axis:               woxwidget.Horizontal,
				Gap:                s(8),
				CrossAxisAlignment: woxwidget.CrossAxisCenter,
				Children: []woxwidget.Widget{
					woxwidget.Expanded{Child: authorStatsFlex},
					badgesRow,
				},
			})
		} else {
			identityLines = append(identityLines, badgesRow)
		}
	} else if authorStatsFlex != nil {
		identityLines = append(identityLines, authorStatsFlex)
	}

	identityChildren := make([]woxwidget.Widget, 0, 2)
	if icon != nil {
		identityChildren = append(identityChildren, icon)
	}
	identityChildren = append(identityChildren, woxwidget.Expanded{
		Child: woxwidget.Flex{
			Axis:     woxwidget.Vertical,
			Gap:      s(4),
			Children: identityLines,
		},
	})
	identityRow := woxwidget.Flex{
		Axis:               woxwidget.Horizontal,
		Gap:                iconGap,
		CrossAxisAlignment: woxwidget.CrossAxisCenter,
		Children:           identityChildren,
	}

	padX := s(14)
	innerWidth := max(float32(0), props.Width-2*padX)
	descriptionWidth := max(float32(0), innerWidth-textIndent)
	descriptionBlock := woxwidget.Container{
		Padding: woxwidget.Insets{Left: textIndent},
		Child: woxwidget.Keyed{
			Key: "plugin-preview-description",
			Child: woxwidget.TextBlock{
				Value:         props.Description,
				Width:         descriptionWidth,
				MaxLines:      2,
				MinLineHeight: s(18),
				Style:         woxui.TextStyle{Size: s(12)},
				Color:         props.Theme.PreviewText,
			},
		},
	}

	headerLines := []woxwidget.Widget{identityRow}
	if hasBadges && !inlineBadges {
		headerLines = append(headerLines, woxwidget.Container{
			Padding: woxwidget.Insets{Left: textIndent},
			Child:   badgesRow,
		})
	}
	headerLines = append(headerLines, descriptionBlock)

	header := woxwidget.Container{
		Width:   props.Width,
		Height:  headerHeight,
		Padding: woxwidget.Insets{Left: padX, Top: s(12), Right: padX, Bottom: s(4)},
		Child: woxwidget.Flex{
			Axis:     woxwidget.Vertical,
			Gap:      s(6),
			Children: headerLines,
		},
	}

	if props.Screenshot == nil || props.Height <= headerHeight+PluginDetailPreviewMinScreenshotSpace(props.DensityScale) {
		return woxwidget.Container{Width: props.Width, Height: props.Height, Radius: 10, Color: props.Theme.QueryBackground, Child: header}
	}
	return woxwidget.Container{
		Width:  props.Width,
		Height: props.Height,
		Radius: 10,
		Color:  props.Theme.QueryBackground,
		Child: woxwidget.Flex{
			Axis:     woxwidget.Vertical,
			Gap:      PluginDetailPreviewScreenshotGap(props.DensityScale),
			Children: []woxwidget.Widget{header, props.Screenshot},
		},
	}
}

func pluginDetailBadges(props PluginDetailPreviewProps, s func(float32) float32) []woxwidget.Widget {
	chips := make([]woxwidget.Widget, 0, 4)
	chipHeight := s(24)
	if props.Runtime != "" {
		runtimeChildren := make([]woxwidget.Widget, 0, 2)
		if props.RuntimeIcon != nil {
			runtimeChildren = append(runtimeChildren, woxwidget.Image{
				Source: props.RuntimeIcon,
				Width:  s(14),
				Height: s(14),
				Fit:    woxwidget.ImageFitContain,
			})
		}
		runtimeChildren = append(runtimeChildren, woxwidget.Text{
			Value: props.Runtime,
			Style: woxui.TextStyle{Size: s(12)},
			Color: props.Theme.ResultSubtitle,
		})
		chips = append(chips, woxwidget.Keyed{
			Key: woxwidget.Key("plugin-preview-runtime"),
			Child: woxwidget.Gesture{
				ID:        "plugin-preview-runtime",
				OnHoverAt: props.OnRuntimeHover,
				Child: woxwidget.Container{
					Padding: woxwidget.Insets{Left: s(4), Top: s(2), Right: s(4), Bottom: s(2)},
					Child: woxwidget.Flex{
						Axis:               woxwidget.Horizontal,
						Gap:                s(5),
						CrossAxisAlignment: woxwidget.CrossAxisCenter,
						Children:           runtimeChildren,
					},
				},
			},
		})
	}
	if props.WidgetsIcon != nil {
		chips = append(chips, woxwidget.Keyed{
			Key: woxwidget.Key("plugin-preview-widgets"),
			Child: woxwidget.Gesture{
				ID:        "plugin-preview-widgets",
				OnHoverAt: props.OnWidgetsHover,
				Child: woxwidget.Align{
					Width:      s(20),
					Height:     chipHeight,
					Horizontal: 0.5,
					Vertical:   0.5,
					Child:      woxwidget.Image{Source: props.WidgetsIcon, Width: s(15), Height: s(15), Fit: woxwidget.ImageFitContain},
				},
			},
		})
	}
	if props.SandboxedIcon != nil {
		chips = append(chips, woxwidget.Keyed{
			Key: woxwidget.Key("plugin-preview-sandboxed"),
			Child: woxwidget.Gesture{
				ID:        "plugin-preview-sandboxed",
				OnHoverAt: props.OnSandboxedHover,
				Child: woxwidget.Align{
					Width:      s(20),
					Height:     chipHeight,
					Horizontal: 0.5,
					Vertical:   0.5,
					Child:      woxwidget.Image{Source: props.SandboxedIcon, Width: s(15), Height: s(15), Fit: woxwidget.ImageFitContain},
				},
			},
		})
	}
	if props.WebsiteLabel != "" {
		controlsTheme := props.Theme.Controls
		controlsTheme.Text = props.Theme.PreviewText
		controlsTheme.DensityScale = props.DensityScale
		chips = append(chips, woxcomponent.WoxButton(woxcomponent.ButtonProps{
			ID:             "plugin-preview-website",
			Label:          props.WebsiteLabel,
			Role:           woxui.AccessibilityRoleLink,
			Icon:           props.WebsiteIcon,
			IconSize:       s(14),
			IconGap:        s(4),
			FontSize:       12,
			Height:         chipHeight,
			Padding:        woxwidget.Insets{Left: s(5), Right: s(5)},
			IntrinsicWidth: true,
			Variant:        woxcomponent.ButtonText,
			OnTap:          props.OnWebsite,
			Theme:          controlsTheme,
		}))
	}
	return chips
}

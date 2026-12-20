package woxview

import (
	"fmt"
	"strings"

	component "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
)

const maxMarkdownLinkStyles = 19 // up to 16 custom schemes + http, https, mailto

// MarkdownInlineStyle reuses WoxView SpanStyle plus paint-only surface properties
// so link pills and highlights do not alter single-line cursor or selection geometry.
type MarkdownInlineStyle struct {
	SpanStyle
	BackgroundColor Color `json:"backgroundColor,omitempty"`
	BorderColor     Color `json:"borderColor,omitempty"`
	BorderWidth     Size  `json:"borderWidth,omitempty,omitzero"`
	BorderRadius    Size  `json:"borderRadius,omitempty,omitzero"`
}

// MarkdownLinkStyle customizes the appearance and clickability of links matching Scheme.
type MarkdownLinkStyle struct {
	Scheme      string              `json:"scheme"`
	Style       MarkdownInlineStyle `json:"style,omitempty"`
	Interactive *bool               `json:"interactive,omitempty"`
}

func validateMarkdownCustomLinkSchemes(schemes []string) error {
	if len(schemes) > maxMarkdownEditorCustomLinkSchemes {
		return fmt.Errorf("customLinkSchemes exceeds %d entries", maxMarkdownEditorCustomLinkSchemes)
	}
	seen := make(map[string]bool, len(schemes))
	for _, scheme := range schemes {
		if err := component.ValidateCustomLinkScheme(scheme); err != nil {
			return err
		}
		key := strings.ToLower(scheme)
		if seen[key] {
			return fmt.Errorf("duplicate customLinkSchemes entry %q", scheme)
		}
		seen[key] = true
	}
	return nil
}

func isBuiltInMarkdownLinkScheme(scheme string) bool {
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return true
	default:
		return false
	}
}

func validateMarkdownLinkStyles(styles []MarkdownLinkStyle, customLinkSchemes []string) error {
	if len(styles) > maxMarkdownLinkStyles {
		return fmt.Errorf("linkStyles exceeds %d entries", maxMarkdownLinkStyles)
	}
	allowed := make(map[string]bool, len(customLinkSchemes))
	for _, scheme := range customLinkSchemes {
		allowed[strings.ToLower(scheme)] = true
	}
	seen := make(map[string]bool, len(styles))
	for i, entry := range styles {
		scheme := strings.ToLower(entry.Scheme)
		if entry.Scheme == "" {
			return fmt.Errorf("linkStyles[%d].scheme is required", i)
		}
		if !isBuiltInMarkdownLinkScheme(scheme) {
			if err := component.ValidateCustomLinkScheme(entry.Scheme); err != nil {
				return fmt.Errorf("linkStyles[%d].scheme: %w", i, err)
			}
			if !allowed[scheme] {
				return fmt.Errorf("linkStyles[%d].scheme %q must be declared in customLinkSchemes", i, entry.Scheme)
			}
		}
		if seen[scheme] {
			return fmt.Errorf("duplicate linkStyles scheme %q", entry.Scheme)
		}
		seen[scheme] = true
		s := entry.Style
		if err := (Style{
			Color:           s.Color,
			FontWeight:      s.FontWeight,
			FontFamily:      s.FontFamily,
			BackgroundColor: s.BackgroundColor,
			BorderColor:     s.BorderColor,
			BorderWidth:     s.BorderWidth,
			BorderRadius:    s.BorderRadius,
		}).validate(); err != nil {
			return fmt.Errorf("linkStyles[%d].style: %w", i, err)
		}
	}
	return nil
}

// activeMarkdownLinkSchemes returns all custom schemes when onLinkPress is bound,
// or only custom schemes marked interactive: false so styled non-interactive spans
// still work without enabling arbitrary custom scheme click handling.
func activeMarkdownLinkSchemes(hasLinkHandler bool, customLinkSchemes []string, styles []MarkdownLinkStyle) []string {
	if len(customLinkSchemes) == 0 {
		return nil
	}
	if hasLinkHandler {
		return customLinkSchemes
	}
	nonInteractive := make(map[string]bool, len(styles))
	for _, entry := range styles {
		if entry.Interactive != nil && !*entry.Interactive {
			nonInteractive[strings.ToLower(entry.Scheme)] = true
		}
	}
	if len(nonInteractive) == 0 {
		return nil
	}
	var filtered []string
	for _, scheme := range customLinkSchemes {
		if nonInteractive[strings.ToLower(scheme)] {
			filtered = append(filtered, scheme)
		}
	}
	return filtered
}

func resolveMarkdownLinkStyles(styles []MarkdownLinkStyle, theme component.ControlTheme) []component.MarkdownLinkStyle {
	if len(styles) == 0 {
		return nil
	}
	resolved := make([]component.MarkdownLinkStyle, 0, len(styles))
	for _, entry := range styles {
		out := component.MarkdownLinkStyle{
			Scheme:      strings.ToLower(entry.Scheme),
			Italic:      entry.Style.Italic,
			Underline:   entry.Style.Underline,
			Interactive: entry.Interactive,
		}
		if entry.Style.Color != (Color{}) {
			out.Color = entry.Style.Color.resolve(theme, component.DocumentListMarkerColor)
			out.HasColor = true
		}
		if entry.Style.BackgroundColor != (Color{}) {
			out.Background = entry.Style.BackgroundColor.resolve(theme, woxui.Color{})
			out.HasBackground = true
		}
		if entry.Style.BorderColor != (Color{}) {
			out.BorderColor = entry.Style.BorderColor.resolve(theme, woxui.Color{})
			out.HasBorderColor = true
		}
		if entry.Style.BorderWidth != (Size{}) {
			out.BorderWidth = entry.Style.BorderWidth.resolve(theme)
		}
		if entry.Style.BorderRadius != (Size{}) {
			out.BackgroundRadius = entry.Style.BorderRadius.resolve(theme)
		}
		switch entry.Style.FontWeight {
		case FontWeightRegular:
			out.FontWeight = woxui.FontWeightRegular
			out.HasFontWeight = true
		case FontWeightSemibold, FontWeightBold:
			out.FontWeight = woxui.FontWeightSemibold
			out.HasFontWeight = true
		}
		switch entry.Style.FontFamily {
		case FontFamilyUI:
			out.FontFamily = woxui.FontFamilyUI
			out.HasFontFamily = true
		case FontFamilyMonospace:
			out.FontFamily = woxui.FontFamilyMonospace
			out.HasFontFamily = true
		}
		resolved = append(resolved, out)
	}
	return resolved
}

package view

import (
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

const (
	tableSurfaceHeaderHeight = float32(32)
	tableSurfaceRowHeight    = float32(36)
	tableSurfaceBorderWidth  = woxcomponent.TableGridBorderWidth
)

// tableSurfaceStyle keeps every column-based table on the same theme-derived visual tokens.
type tableSurfaceStyle struct {
	headerHeight, rowHeight float32
	headerBackground        woxui.Color
	bodyBackground          woxui.Color
	headerText              woxui.Color
	border                  woxui.Color
	rowDivider              woxui.Color
}

// newTableSurfaceStyle resolves the shared table dimensions and colors for the active theme.
func newTableSurfaceStyle(theme woxcomponent.ControlTheme) tableSurfaceStyle {
	return tableSurfaceStyle{
		headerHeight: theme.Scaled(tableSurfaceHeaderHeight), rowHeight: theme.Scaled(tableSurfaceRowHeight),
		headerBackground: tableSurfaceAlpha(theme.Text, 10),
		bodyBackground:   tableSurfaceAlpha(theme.Text, 4),
		headerText:       theme.TextSecondary,
		border:           tableSurfaceAlpha(theme.Border, min(theme.Border.A, 32)),
		rowDivider:       tableSurfaceAlpha(theme.Border, min(theme.Border.A, 20)),
	}
}

func tableSurfaceAlpha(color woxui.Color, alpha uint8) woxui.Color {
	color.A = alpha
	return color
}

// tableSurfaceCell maps Settings table colors onto the shared collapsed grid cell.
func tableSurfaceCell(width, height float32, style tableSurfaceStyle, bottom bool, padding woxwidget.Insets, child woxwidget.Widget) woxwidget.Container {
	border := style.rowDivider
	if height == style.headerHeight {
		border = style.border
	}
	return woxcomponent.WoxTableGridCell(woxcomponent.TableGridCellProps{
		Width: width, Height: height, Border: border,
		Bottom: bottom, Padding: padding, Child: child,
	})
}

// formTableGridChrome wraps a Settings table in the shared 1px outer frame.
func formTableGridChrome(props FormTableFieldProps, width, height float32, child woxwidget.Widget) woxwidget.Widget {
	style := newTableSurfaceStyle(props.Theme)
	return woxcomponent.WoxSettingsTableFrame(width, height, style.headerHeight, style.border, style.headerBackground, style.bodyBackground, child)
}

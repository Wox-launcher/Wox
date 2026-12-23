package contract

import (
	"context"
	"wox/common/widget"
	"wox/plugin"
)

// Widgets exposes local layout and provider operations to the primary launcher.
type Widgets interface {
	Layout() widget.Layout
	DesktopLayout() widget.DesktopLayout
	Catalog(context.Context) []plugin.WidgetCandidate
	Failed(string) bool
	LastError(string) string
	Edit(func(*widget.Layout) error) error
	EditDesktop(func(*widget.DesktopLayout) error) error
	Observe(bool, func())
	ObservePreview(func())
	ObserveDesktop(func())
	Refresh(widget.Reason, string)
	RunAction(context.Context, string, string) error
}
type WidgetServices interface{ Widgets() Widgets }

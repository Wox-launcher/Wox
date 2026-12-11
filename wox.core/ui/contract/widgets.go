package contract

import (
	"context"
	"wox/common/widget"
	"wox/plugin"
)

// Widgets exposes local layout and provider operations to the primary launcher.
type Widgets interface {
	Layout() widget.Layout
	Catalog(context.Context) []plugin.WidgetCandidate
	Failed(string) bool
	LastError(string) string
	Edit(func(*widget.Layout) error) error
	Observe(bool, func())
	ObservePreview(func())
	Refresh(widget.Reason, string)
	RunAction(context.Context, string, string) error
}
type WidgetServices interface{ Widgets() Widgets }

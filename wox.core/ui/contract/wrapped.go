package contract

import (
	"context"
	"wox/wrapped"
)

// WrappedServices exposes annual Wrapped report aggregation and note persistence.
type WrappedServices interface {
	WrappedReport(ctx context.Context, sessionID string, year int) (wrapped.YearReport, error)
	SaveWrappedNote(ctx context.Context, sessionID string, year int, note string) error
}

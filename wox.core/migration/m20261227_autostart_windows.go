package migration

import (
	"context"
	"testing"
	"wox/util"
	"wox/util/autostart"

	"gorm.io/gorm"
)

func init() {
	if util.IsProd() && !util.IsTestMode() && !testing.Testing() {
		Register(&windowsAutostartMigration{})
	}
}

type windowsAutostartMigration struct{}

func (*windowsAutostartMigration) ID() string { return "20261227_autostart_windows" }

func (*windowsAutostartMigration) Description() string {
	return "Quote approved legacy Wox Run commands and update moved executable paths."
}

// An unreadable or custom Run command must not block unrelated database
// migrations. Startup checks retry repairs if the entry later becomes readable.
func (*windowsAutostartMigration) Up(ctx context.Context, tx *gorm.DB) error {
	if status, _ := autostart.ReadStatus(); status != autostart.Stale {
		return nil
	}
	return autostart.RepairStale()
}

package migration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"wox/database"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The process logger outlives individual migration fixtures. File maintenance
// can recreate a test's log directory while t.TempDir is removing it.
func TestMain(m *testing.M) {
	util.InitChildLogger(os.Stderr, "info")
	os.Exit(m.Run())
}

// A named SQLite memory database survives until its last connection closes.
// Release the pool after each test so repeated runs start with an empty database.
func openMigrationTestDB(t *testing.T, models ...any) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	require.NoError(t, db.AutoMigrate(models...))
	return db
}

func TestBackupBeforeMigrationsCreatesMissingRoot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, database.FileName)), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	require.NoError(t, db.Create(&database.WoxSetting{Key: "test-setting", Value: "retained"}).Error)

	root := filepath.Join(dir, "profile", "backup")
	require.NoDirExists(t, root)
	require.NoError(t, backupBeforeMigrations(ctx, db, root))

	snapshots, err := filepath.Glob(filepath.Join(root, "pre_migration_*", database.FileName))
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	require.NoError(t, database.CheckDatabaseFile(ctx, snapshots[0]))
}

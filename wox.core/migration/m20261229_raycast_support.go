package migration

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gorm.io/gorm"
	"wox/util"
)

func init() { Register(&raycastSupportMigration{}) }

type raycastSupportMigration struct{}

func (*raycastSupportMigration) ID() string { return "20261229_raycast_support" }
func (*raycastSupportMigration) Description() string {
	return "Preserve Raycast support files outside the disposable cache."
}

// Up also preserves files for temporarily uninstalled extensions with retained data.
func (*raycastSupportMigration) Up(ctx context.Context, _ *gorm.DB) error {
	location := util.GetLocation()
	root := location.GetPluginCacheRootDirectory()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "raycast.") {
			continue
		}
		data, err := location.GetPluginDataDirectory(entry.Name())
		if err != nil {
			continue
		}
		if err := copyRaycastSupport(ctx, filepath.Join(root, entry.Name()), filepath.Join(data, "support")); err != nil {
			return err
		}
	}
	return nil
}

var raycastCacheFile = regexp.MustCompile(`^cache-(?:[0-9a-f]{2})*\.json(?:\.\d+\.tmp)?$`)

// copyRaycastSupport copies ordinary files without following links or overwriting edits.
// Retain the original tree for rollback. Publish only complete files on retry.
func copyRaycastSupport(ctx context.Context, source, dest string) error {
	if err := os.MkdirAll(dest, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return root.MkdirAll(rel, 0700)
		}
		if !entry.Type().IsRegular() || raycastCacheFile.MatchString(rel) {
			return nil
		}
		if _, err := root.Lstat(rel); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		temp := rel + ".wox-" + util.GetContextTraceId(util.NewTraceContext())
		out, err := root.OpenFile(temp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer root.Remove(temp)
		_, err = io.Copy(out, in)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return root.Rename(temp, rel)
	})
}

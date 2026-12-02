package migration

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"wox/common"
	"wox/util"

	"gorm.io/gorm"
)

func init() { Register(&noteAttachmentMigration{}) }

type noteAttachmentMigration struct{}

func (*noteAttachmentMigration) ID() string { return "20261202_note_attachments" }
func (*noteAttachmentMigration) Description() string {
	return "Copy local Notes attachments to the plugin data directory."
}

// Up preserves immutable attachment IDs, including references in older devices and backups.
func (*noteAttachmentMigration) Up(_ context.Context, _ *gorm.DB) error {
	location := util.GetLocation()
	folder, err := location.GetPluginDataDirectory(common.NotesPluginID)
	if err != nil {
		return err
	}
	return copyNoteAttachments(filepath.Join(location.GetUserDataDirectory(), "notes", "attachments"), filepath.Join(folder, "attachments"))
}

// copyNoteAttachments leaves the original files intact and accepts an already verified copy after a retry.
func copyNoteAttachments(source, destination string) error {
	entries, err := os.ReadDir(source)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || len(entries) == 0 {
		return err
	}
	if err := os.MkdirAll(destination, 0700); err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		src, dst := filepath.Join(source, entry.Name()), filepath.Join(destination, entry.Name())
		if info, err := os.Lstat(dst); err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("unexpected attachment destination: %s", entry.Name())
			}
			same, err := sameFileContents(src, dst)
			if err != nil {
				return err
			}
			if !same {
				return fmt.Errorf("attachment already exists with different contents: %s", entry.Name())
			}
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := copyVerifiedAttachment(src, dst); err != nil {
			return err
		}
	}
	return nil
}

// copyVerifiedAttachment publishes only a complete verified file.
func copyVerifiedAttachment(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".note-migration-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, copyErr := io.Copy(tmp, in)
	closeErr := tmp.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	same, err := sameFileContents(source, tmp.Name())
	if err != nil {
		return err
	}
	if !same {
		return errors.New("attachment copy failed verification")
	}
	return os.Rename(tmp.Name(), destination)
}

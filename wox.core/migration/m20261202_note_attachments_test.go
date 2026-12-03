package migration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Upgrades and retries must preserve existing file references on both sides.
func TestStandaloneNoteAttachmentMigration(t *testing.T) {
	root := t.TempDir()
	old, next := filepath.Join(root, "notes", "attachments"), filepath.Join(root, "plugin-data", "note", "attachments")
	require.NoError(t, copyNoteAttachments(old, next))
	require.NoError(t, os.MkdirAll(old, 0700))
	source, dest := filepath.Join(old, "p.png"), filepath.Join(next, "p.png")
	require.NoError(t, os.WriteFile(source, []byte("original"), 0600))
	require.NoError(t, copyNoteAttachments(old, next))
	require.NoError(t, copyNoteAttachments(old, next))
	for _, p := range []string{source, dest} {
		data, err := os.ReadFile(p)
		require.NoError(t, err)
		require.Equal(t, "original", string(data))
	}
	require.NoError(t, os.WriteFile(dest, []byte("different"), 0600))
	require.Error(t, copyNoteAttachments(old, next))
	data, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Equal(t, "different", string(data))
}

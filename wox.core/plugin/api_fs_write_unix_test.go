//go:build unix

package plugin

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteAPIsRejectSpecialFilesFIFO(t *testing.T) {
	_, vault := setupTempWriteVault(t)
	inst, api := openFSWriteTestPlugin(t, "fs-write-fifo", []string{".md"}, nil)
	_, err := inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: vault, Kind: FilesystemGrantDirectory}})
	require.NoError(t, err)

	fifoPath := filepath.Join(vault, "pipe.md")
	require.NoError(t, syscall.Mkfifo(fifoPath, 0o600))

	wRes := api.WriteFile(t.Context(), WriteFileOption{Path: fifoPath, Data: strPtr("x")})
	assert.False(t, wRes.Success)
	assert.Equal(t, FilesystemErrorInvalidPath, wRes.ErrorCode)

	mRes := api.MovePath(t.Context(), MovePathOption{SourcePath: fifoPath, DestPath: filepath.Join(vault, "moved.md")})
	assert.False(t, mRes.Success)
	assert.Equal(t, FilesystemErrorInvalidPath, mRes.ErrorCode)

	dRes := api.DeletePath(t.Context(), DeletePathOption{Path: fifoPath})
	assert.False(t, dRes.Success)
	assert.Equal(t, FilesystemErrorInvalidPath, dRes.ErrorCode)
}

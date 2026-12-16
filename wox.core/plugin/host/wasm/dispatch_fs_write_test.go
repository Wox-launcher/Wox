package wasm

import (
	"context"
	"encoding/json"
	"testing"

	"wox/plugin"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fsWriteDispatchMockAPI struct {
	milestone1DispatchAPI
	lastWrite  plugin.WriteFileOption
	lastMkdir  plugin.CreateDirOption
	lastMove   plugin.MovePathOption
	lastDelete plugin.DeletePathOption
}

func (a *fsWriteDispatchMockAPI) WriteFile(_ context.Context, opt plugin.WriteFileOption) plugin.WriteFileResult {
	a.lastWrite = opt
	return plugin.WriteFileResult{Success: true, Path: opt.Path, Size: 2, Version: "sha256:abc"}
}

func (a *fsWriteDispatchMockAPI) CreateDir(_ context.Context, opt plugin.CreateDirOption) plugin.CreateDirResult {
	a.lastMkdir = opt
	return plugin.CreateDirResult{Success: true, Path: opt.Path, Created: true}
}

func (a *fsWriteDispatchMockAPI) MovePath(_ context.Context, opt plugin.MovePathOption) plugin.MovePathResult {
	a.lastMove = opt
	return plugin.MovePathResult{Success: true, Path: opt.DestPath}
}

func (a *fsWriteDispatchMockAPI) DeletePath(_ context.Context, opt plugin.DeletePathOption) plugin.DeletePathResult {
	a.lastDelete = opt
	return plugin.DeletePathResult{Success: true, Path: opt.Path, Trashed: true}
}

func TestWasmDispatchFilesystemWriteAPIs(t *testing.T) {
	api := &fsWriteDispatchMockAPI{}
	ctx := context.Background()

	res, err := apiHandlers["WriteFile"](nil, ctx, api, json.RawMessage(`{"Path":"/vault/a.md","Data":"hi","CreateParents":true}`))
	require.NoError(t, err)
	assert.True(t, res.(plugin.WriteFileResult).Success)
	require.NotNil(t, api.lastWrite.Data)
	assert.Equal(t, "hi", *api.lastWrite.Data)
	assert.True(t, api.lastWrite.CreateParents)

	res, err = apiHandlers["CreateDir"](nil, ctx, api, json.RawMessage(`{"Path":"/vault/sub","Recursive":true}`))
	require.NoError(t, err)
	assert.True(t, res.(plugin.CreateDirResult).Created)
	assert.True(t, api.lastMkdir.Recursive)

	res, err = apiHandlers["MovePath"](nil, ctx, api, json.RawMessage(`{"SourcePath":"/vault/a.md","DestPath":"/vault/b.md","Overwrite":true}`))
	require.NoError(t, err)
	assert.Equal(t, "/vault/b.md", res.(plugin.MovePathResult).Path)
	assert.True(t, api.lastMove.Overwrite)

	res, err = apiHandlers["DeletePath"](nil, ctx, api, json.RawMessage(`{"Path":"/vault/b.md"}`))
	require.NoError(t, err)
	assert.True(t, res.(plugin.DeletePathResult).Trashed)
	assert.Equal(t, "/vault/b.md", api.lastDelete.Path)
}

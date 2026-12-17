package wasm

import (
	"context"
	"encoding/json"
	"testing"

	"wox/plugin"
	"wox/plugin/plugintest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type milestone1DispatchAPI struct {
	plugintest.StubAPI
	called              []string
	lastSaveOpt         plugin.WindowSaveFileOption
	lastToolReg         plugin.RegisterPluginToolOption
	lastResultActionReg plugin.RegisterResultActionOption
	deepLinkRegistered  bool
}

func (a *milestone1DispatchAPI) ReadDataFile(_ context.Context, opt plugin.ReadDataFileOption) plugin.ReadDataFileResult {
	a.called = append(a.called, "ReadDataFile:"+opt.Path)
	return plugin.ReadDataFileResult{Success: true, Found: true, Data: "ok"}
}

func (a *milestone1DispatchAPI) WriteDataFile(_ context.Context, opt plugin.WriteDataFileOption) plugin.WriteDataFileResult {
	a.called = append(a.called, "WriteDataFile:"+opt.Path)
	return plugin.WriteDataFileResult{Success: true}
}

func (a *milestone1DispatchAPI) DeleteDataFile(_ context.Context, opt plugin.DeleteDataFileOption) plugin.DeleteDataFileResult {
	a.called = append(a.called, "DeleteDataFile:"+opt.Path)
	return plugin.DeleteDataFileResult{Success: true}
}

func (a *milestone1DispatchAPI) ListDataFiles(_ context.Context, opt plugin.ListDataFilesOption) plugin.ListDataFilesResult {
	a.called = append(a.called, "ListDataFiles:"+opt.Prefix)
	return plugin.ListDataFilesResult{Success: true, RootPath: "/tmp/data"}
}

func (a *milestone1DispatchAPI) CopyFileToData(_ context.Context, opt plugin.CopyFileToDataOption) plugin.CopyFileToDataResult {
	a.called = append(a.called, "CopyFileToData:"+opt.DestPath)
	return plugin.CopyFileToDataResult{Success: true}
}

func (a *milestone1DispatchAPI) RegisterPluginTool(_ context.Context, opt plugin.RegisterPluginToolOption) plugin.RegisterPluginToolResult {
	a.called = append(a.called, "RegisterPluginTool:"+opt.Tool.Name)
	a.lastToolReg = opt
	return plugin.RegisterPluginToolResult{}
}

func (a *milestone1DispatchAPI) UnregisterPluginTool(_ context.Context, opt plugin.UnregisterPluginToolOption) plugin.UnregisterPluginToolResult {
	a.called = append(a.called, "UnregisterPluginTool:"+opt.Name)
	return plugin.UnregisterPluginToolResult{}
}

func (a *milestone1DispatchAPI) RegisterResultAction(_ context.Context, opt plugin.RegisterResultActionOption) plugin.RegisterResultActionResult {
	a.called = append(a.called, "RegisterResultAction:"+opt.Action.Id)
	a.lastResultActionReg = opt
	return plugin.RegisterResultActionResult{Success: true}
}

func (a *milestone1DispatchAPI) UnregisterResultAction(_ context.Context, opt plugin.UnregisterResultActionOption) plugin.UnregisterResultActionResult {
	a.called = append(a.called, "UnregisterResultAction:"+opt.Id)
	return plugin.UnregisterResultActionResult{Success: true}
}

func (a *milestone1DispatchAPI) OnDeepLink(_ context.Context, cb func(context.Context, map[string]string)) {
	a.called = append(a.called, "OnDeepLink")
	a.deepLinkRegistered = cb != nil
}

func (a *milestone1DispatchAPI) MarkAttentionRead(_ context.Context, option plugin.MarkAttentionReadOption) plugin.MarkAttentionReadResult {
	return plugin.MarkAttentionReadResult{Success: option.Key == "thread:42"}
}

func TestWasmDispatchRoutesMilestone1APIs(t *testing.T) {
	ctx := context.Background()
	api := &milestone1DispatchAPI{}
	wp := &WasmPlugin{
		metadata: plugin.Metadata{Id: "test-plugin"},
		api:      api,
	}

	dispatch := func(method string, params any) any {
		raw, err := json.Marshal(params)
		require.NoError(t, err)
		res, err := wp.dispatchAPI(ctx, api, hostAPIRequest{Method: method, Params: raw})
		require.NoError(t, err, method)
		return res
	}

	read := dispatch("MarkAttentionRead", map[string]string{"key": "thread:42"})
	assert.Equal(t, plugin.MarkAttentionReadResult{Success: true}, read)

	dispatch("WriteDataFile", plugin.WriteDataFileOption{Path: "a.txt", Data: "hi"})
	dispatch("ReadDataFile", plugin.ReadDataFileOption{Path: "a.txt"})
	dispatch("ListDataFiles", plugin.ListDataFilesOption{Prefix: "attachments"})
	dispatch("CopyFileToData", plugin.CopyFileToDataOption{SourcePath: "/tmp/s", DestPath: "attachments/s"})
	dispatch("DeleteDataFile", plugin.DeleteDataFileOption{Path: "a.txt"})

	dispatch("RegisterPluginTool", map[string]any{
		"Tool":       plugin.PluginToolDescriptor{Name: "create_note", Description: "Create note"},
		"CallbackId": "cb-tool-1",
	})
	assert.NotNil(t, api.lastToolReg.Handler)
	dispatch("UnregisterPluginTool", plugin.UnregisterPluginToolOption{Name: "create_note"})

	dispatch("RegisterResultAction", map[string]any{
		"Action": plugin.ResultActionDescriptor{
			Id:   "save_to_notes",
			Type: plugin.QueryResultActionTypeExecute,
			Name: "Save to Notes",
		},
		"CallbackId": "cb-action-1",
	})
	assert.NotNil(t, api.lastResultActionReg.Handler)
	dispatch("UnregisterResultAction", plugin.UnregisterResultActionOption{Id: "save_to_notes"})

	dispatch("OnDeepLink", map[string]string{"callbackId": "dl-1"})
	assert.True(t, api.deepLinkRegistered)

	assert.Equal(t, []string{
		"WriteDataFile:a.txt",
		"ReadDataFile:a.txt",
		"ListDataFiles:attachments",
		"CopyFileToData:attachments/s",
		"DeleteDataFile:a.txt",
		"RegisterPluginTool:create_note",
		"UnregisterPluginTool:create_note",
		"RegisterResultAction:save_to_notes",
		"UnregisterResultAction:save_to_notes",
		"OnDeepLink",
	}, api.called)
}

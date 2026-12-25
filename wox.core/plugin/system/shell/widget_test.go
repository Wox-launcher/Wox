package shell

import (
	"context"
	"encoding/json"
	"testing"
	"wox/common/icons"
	"wox/common/widget"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"

	"github.com/stretchr/testify/require"
)

func TestShellCommandsWidgetSnapshotsAndPrivacy(t *testing.T) {
	ctx := context.Background()
	raw, err := json.Marshal([]shellCommand{
		{Alias: "Build App", Command: "make secret-token-build", Interpreter: "sh"},
		{Alias: "Quick Deploy", Command: "deploy-secret.sh", Silent: true},
		{Alias: "Greet", Command: "echo {wox:query}", Interpreter: "sh"},
		{Alias: "Selection Echo", Command: "echo {wox:selected_text}", ShowInSelection: true},
		{Alias: "Explorer LS", Command: "ls", WorkingDirectory: "{wox:file_explorer_path}"},
		{Alias: "Disabled Cmd", Command: "echo off", Disabled: true},
	})
	require.NoError(t, err)

	api := &shellQueryTestAPI{settings: map[string]string{shellCommandsSettingKey: string(raw)}}
	p := &ShellPlugin{api: api}
	md := p.GetMetadata()
	require.NoError(t, md.ValidateWidgets())

	req := widget.Request{InstanceId: "shell-card", WidgetId: shellCommandsWidgetID}
	res, err := p.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{Instances: []widget.Request{req}})
	require.NoError(t, err)
	require.Len(t, res.Snapshots, 1)

	snap := res.Snapshots[0]
	require.NoError(t, snap.Validate(widget.List))
	require.Len(t, snap.Items, 3)
	require.Equal(t, []string{"Build App", "Quick Deploy", "Greet"}, []string{snap.Items[0].Title, snap.Items[1].Title, snap.Items[2].Title})
	require.Equal(t, "run/build app", snap.Items[0].ActionId)
	require.Equal(t, "run/quick deploy", snap.Items[1].ActionId)
	require.Equal(t, "query/greet", snap.Items[2].ActionId)

	require.Equal(t, icons.ActionExecute, snap.Actions[0].PanelIconName)
	require.Equal(t, icons.ActionEdit, snap.Actions[2].PanelIconName)

	// Cached widget snapshots must not leak raw command scripts.
	encoded, err := json.Marshal(snap)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "secret-token-build")
	require.NotContains(t, string(encoded), "deploy-secret.sh")
	require.NotContains(t, string(encoded), "PanelIconName")
}

func TestShellCommandsWidgetRunAndQueryActions(t *testing.T) {
	ctx := context.Background()
	raw, err := json.Marshal([]shellCommand{
		{Alias: "Hello", Command: "echo widget-hello", Interpreter: "sh"},
		{Alias: "Greet", Command: "echo {wox:query}", Interpreter: "sh"},
	})
	require.NoError(t, err)

	api := &shellQueryTestAPI{settings: map[string]string{shellCommandsSettingKey: string(raw)}}
	p := &ShellPlugin{api: api}
	req := widget.Request{InstanceId: "shell-card", WidgetId: shellCommandsWidgetID}

	// Query-argument command prefills alias + space into the launcher query box.
	actionRes, err := p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: "query/greet"})
	require.NoError(t, err)
	require.True(t, actionRes.Success)
	require.Equal(t, "Greet ", api.changedQuery.QueryText)

	// Non-silent command starts a session and switches to "> " focused on that command + session.
	actionRes, err = p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: "run/hello"})
	require.NoError(t, err)
	require.True(t, actionRes.Success)
	require.Equal(t, "> ", api.changedQuery.QueryText)
	require.Equal(t, "Hello", api.changedQuery.ContextData[QueryContextFocusSavedCommandKey])
	focusedSessionID := api.changedQuery.ContextData[QueryContextFocusSessionKey]
	require.NotEmpty(t, focusedSessionID)

	// The resulting "> " query promotes the widget-launched command to rank first and attaches its session.
	queryRes := p.Query(ctx, plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
		ContextData:    api.changedQuery.ContextData,
	})
	var helloRow *plugin.QueryResult
	for i := range queryRes.Results {
		if queryRes.Results[i].Title == "Hello" {
			helloRow = &queryRes.Results[i]
			break
		}
	}
	require.NotNil(t, helloRow)
	require.Equal(t, int64(400), helloRow.GroupScore)
	require.Equal(t, int64(20000), helloRow.Score)
	var opts interactive.Options
	require.NoError(t, json.Unmarshal([]byte(helloRow.Preview.PreviewData), &opts))
	require.Equal(t, interactive.PreviewModeSession, opts.Mode)
	require.Equal(t, focusedSessionID, opts.SessionID)

	// Empty state validates cleanly when no commands are configured.
	delete(api.settings, shellCommandsSettingKey)
	emptyRes, err := p.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{Instances: []widget.Request{req}})
	require.NoError(t, err)
	require.NoError(t, emptyRes.Snapshots[0].Validate(widget.List))
	require.Empty(t, emptyRes.Snapshots[0].Items)
	require.NotNil(t, emptyRes.Snapshots[0].EmptyState)

	// Stale action against a removed command is safely ignored.
	staleRes, err := p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: "run/hello"})
	require.NoError(t, err)
	require.False(t, staleRes.Success)
}

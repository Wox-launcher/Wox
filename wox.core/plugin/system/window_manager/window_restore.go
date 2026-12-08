package window_manager

import (
	"context"
	"fmt"
	"strings"
	"wox/plugin"
	"wox/util"
)

// RestoreQueryResult rebuilds window manager results from saved restore data.
func (p *WindowManagerPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	switch strings.TrimSpace(request.Data[windowManagerRestoreTypeKey]) {
	case windowManagerRestoreTypeCommand:
		return p.restoreCommand(ctx, request)
	case windowManagerRestoreTypeGroup:
		if util.IsHyprlandSession() {
			return nil, fmt.Errorf("saved window layouts are unavailable on Hyprland")
		}
		return p.restoreGroup(ctx, request)
	case "hyprland-window":
		if util.IsHyprlandSession() {
			return p.restoreHyprlandWindow(ctx, request.Data)
		}
		return nil, fmt.Errorf("Hyprland window is unavailable")
	default:
		return nil, fmt.Errorf("unknown window manager restore type")
	}
}

// restoreCommand restores a command only when the query env has an active target window.
func (p *WindowManagerPlugin) restoreCommand(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	commandName := strings.TrimSpace(request.Data[windowManagerRestoreCommandKey])
	command, ok := findWindowManagerCommand(commandName)
	if util.IsHyprlandSession() {
		command, ok = findHyprlandCommand(commandName)
	}
	if !ok {
		return nil, fmt.Errorf("window manager command not found: %s", commandName)
	}
	if !hasActiveWindow(request.Env) {
		return nil, fmt.Errorf("window manager command requires an active window")
	}
	if util.IsHyprlandSession() && isHyprlandSwapCommand(command.Op) && !hyprlandSwapAvailable(request.Env, command.Op) {
		return nil, fmt.Errorf("no adjacent tiled window")
	}
	if util.IsHyprlandSession() && isHyprlandDisplayCommand(command.Op) && !hyprlandHasMultipleDisplays() {
		return nil, fmt.Errorf("no other display is available")
	}
	if util.IsHyprlandSession() && strings.HasPrefix(commandName, "workspace-") {
		workspace, err := hyprlandTargetWorkspace(request.Env)
		if err != nil || commandName == fmt.Sprintf("workspace-%d", workspace) {
			return nil, fmt.Errorf("workspace target is unavailable or already current")
		}
	}

	result := p.commandResult(ctx, plugin.Query{Env: request.Env}, command, 0)
	return &result, nil
}

// restoreGroup restores the latest saved workspace layout for the recorded group id.
func (p *WindowManagerPlugin) restoreGroup(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	groupID := strings.TrimSpace(request.Data[windowManagerRestoreGroupIDKey])
	if groupID == "" {
		return nil, fmt.Errorf("empty window manager group id")
	}

	for _, group := range p.loadWindowGroups(ctx) {
		if group.Id == groupID {
			result := p.windowGroupResult(ctx, group, 0)
			return &result, nil
		}
	}
	return nil, fmt.Errorf("window manager group not found: %s", groupID)
}

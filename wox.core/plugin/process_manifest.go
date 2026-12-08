package plugin

import (
	"context"
	"fmt"
	"regexp"
)

type ManifestTool struct {
	PluginToolDescriptor
	Handler string
}
type ManifestResultAction struct {
	ResultActionDescriptor
	Handler string
}

// Manifest handlers name public methods on the SDK plugin object.
var manifestHandlerName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

type manifestDispatcher interface {
	InvokeManifestTool(context.Context, string, InvokePluginToolHandlerOption) InvokePluginToolHandlerResult
	InvokeManifestAction(context.Context, string, any) error
	InvokeManifestMRURestore(context.Context, string, MRUData) (*QueryResult, error)
	RunScheduled(context.Context, string) error
}

type alarmDispatcher interface {
	RunAlarm(context.Context, PluginAlarm) error
}

// indexProcessManifest installs immutable registrations with no host startup.
func (l *pluginLifecycle) indexProcessManifest(ctx context.Context, i *Instance) error {
	for _, tool := range i.Metadata.PluginTools {
		option := RegisterPluginToolOption{Tool: tool.PluginToolDescriptor, Handler: func(ctx context.Context, args InvokePluginToolHandlerOption) InvokePluginToolHandlerResult {
			dispatcher, ok := i.Implementation().(manifestDispatcher)
			if !ok {
				return InvokePluginToolHandlerResult{Error: newPluginToolError(PluginToolErrorPluginUnavailable, "plugin process stopped")}
			}
			return dispatcher.InvokeManifestTool(ctx, tool.Handler, args)
		}}
		result := registerPluginTool(ctx, i, option)
		if result.Error != nil {
			return fmt.Errorf("manifest tool %s: %s", tool.Name, result.Error.Message)
		}
	}
	for _, action := range i.Metadata.ResultActions {
		invoke := func(ctx context.Context, subject any) {
			dispatcher, ok := i.Implementation().(manifestDispatcher)
			if !ok {
				return
			}
			if err := dispatcher.InvokeManifestAction(ctx, action.Handler, subject); err != nil {
				i.API.Log(ctx, LogLevelError, err.Error())
			}
		}
		opt := RegisterResultActionOption{Action: action.ResultActionDescriptor, Handler: func(ctx context.Context, c ResultActionContext) { invoke(ctx, c) }, OnSubmit: func(ctx context.Context, c ResultFormActionContext) { invoke(ctx, c) }}
		r := l.registerResultAction(ctx, i, opt, true)
		if !r.Success {
			return fmt.Errorf("manifest result action %s: %s", action.Id, r.ErrMsg)
		}
	}
	return nil
}

func (i *Instance) isManifestTool(name string) bool {
	for _, t := range i.Metadata.PluginTools {
		if t.Name == name {
			return true
		}
	}
	return false
}

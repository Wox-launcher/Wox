package developerapi

import (
	"context"
	"fmt"
	"os"
	"slices"
	"wox/plugin"
	"wox/util"
)

// InstallPluginResult describes the plugin installed via POST /api/v1/plugins/install.
type InstallPluginResult struct {
	PluginID        string   `json:"pluginId"`
	Name            string   `json:"name"`
	Version         string   `json:"version"`
	Runtime         string   `json:"runtime"`
	TriggerKeywords []string `json:"triggerKeywords"`
}

// installLocalPluginPackage validates and installs a local .wox package via the developer API.
func installLocalPluginPackage(ctx context.Context, rawPath string) (InstallPluginResult, error) {
	filePath, ok := util.PluginPackagePathFromArg(rawPath)
	if !ok || !util.IsPluginPackagePath(filePath) {
		return InstallPluginResult{}, fmt.Errorf("invalid plugin package path: %s", rawPath)
	}
	info, statErr := os.Stat(filePath)
	if statErr != nil {
		return InstallPluginResult{}, statErr
	}
	if info.IsDir() {
		return InstallPluginResult{}, fmt.Errorf("plugin package path is a directory: %s", filePath)
	}

	metadata, err := plugin.GetStoreManager().ParsePluginManifestFromLocal(ctx, filePath)
	if err != nil {
		return InstallPluginResult{}, err
	}

	if err := plugin.GetStoreManager().InstallFromLocalWithProgress(ctx, filePath, nil); err != nil {
		return InstallPluginResult{}, err
	}

	result := InstallPluginResult{
		PluginID:        metadata.Id,
		Name:            metadata.GetName(ctx),
		Version:         metadata.Version,
		Runtime:         metadata.Runtime,
		TriggerKeywords: slices.Clone(metadata.TriggerKeywords),
	}
	if installed := plugin.GetPluginManager().GetPluginInstanceById(metadata.Id); installed != nil {
		result.Name = installed.GetName(ctx)
		result.Version = installed.Metadata.Version
		result.Runtime = installed.Metadata.Runtime
		result.TriggerKeywords = slices.Clone(installed.ConfiguredTriggerKeywords())
	}

	return result, nil
}

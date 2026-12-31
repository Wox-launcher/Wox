package ui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"wox/common"
	"wox/common/widget"
	"wox/network"
	"wox/plugin"
	"wox/plugin/thirdparty/settings"
	"wox/setting"
	"wox/ui/contract"
	"wox/ui/dto"
	"wox/util/processmemory"

	"github.com/samber/lo"
)

// OnboardingPlugins resolves installed cards locally and only consults the store for missing ones.
// The store normally has a platform-filtered catalog from startup. Avoid a second network fetch
// and the full Settings conversion just to render a handful of recommendations.
func (s *CoreServices) OnboardingPlugins(ctx context.Context, sessionID string, ids []string, fetchIfMissing bool) ([]contract.OnboardingPlugin, error) {
	ctx = uiServiceContext(ctx, sessionID)
	cards := make([]contract.OnboardingPlugin, 0, len(ids))
	var manifests []plugin.StorePluginManifest
	storeLoaded := false
	offline := network.IsOffline()
	for _, id := range ids {
		if instance, ok := findPluginInstance(id); ok {
			cards = append(cards, contract.OnboardingPlugin{
				ID: id, Name: instance.GetName(ctx), TriggerKeywords: instance.ConfiguredTriggerKeywords(),
				Icon: resolvePluginInstanceIcon(ctx, instance), IsInstalled: true,
			})
			continue
		}
		if offline {
			continue
		}
		if !storeLoaded {
			storeLoaded = true
			store := plugin.GetStoreManager()
			manifests = store.Search(ctx, "")
			// Startup publishes the catalog through ReloadSettingPlugins. Only a direct visit
			// with no cards should retry a missing catalog over the network.
			if fetchIfMissing && len(manifests) == 0 {
				manifests = store.GetStorePluginManifests(ctx)
			}
		}
		for _, manifest := range manifests {
			if manifest.Id != id {
				continue
			}
			card := contract.OnboardingPlugin{ID: id, Name: manifest.GetName(ctx), TriggerKeywords: slices.Clone(manifest.TriggerKeywords)}
			if manifest.IconEmoji != "" {
				card.Icon = common.NewWoxImageEmoji(manifest.IconEmoji)
			} else if manifest.IconUrl != "" {
				card.Icon = common.NewWoxImageUrl(manifest.IconUrl)
			}
			cards = append(cards, card)
			break
		}
	}
	if offline && len(cards) == 0 {
		return nil, network.ErrOffline
	}
	return cards, nil
}

// Plugins returns one plugin catalog without exposing the HTTP DTO boundary.
func (s *CoreServices) Plugins(ctx context.Context, sessionID string, catalog contract.PluginCatalog) ([]contract.PluginCatalogItem, error) {
	ctx = uiServiceContext(ctx, sessionID)
	var (
		plugins []dto.PluginDto
		err     error
	)
	switch catalog {
	case contract.PluginCatalogInstalled:
		plugins, err = getInstalledPluginDTOs(ctx)
	case contract.PluginCatalogStore:
		if network.IsOffline() {
			return nil, network.ErrOffline
		}
		plugins, err = getStorePluginDTOs(ctx)
	default:
		return nil, fmt.Errorf("unsupported plugin catalog %q", catalog)
	}
	if err != nil {
		return nil, err
	}

	return pluginCatalogItems(plugins), nil
}

func pluginCatalogItems(plugins []dto.PluginDto) []contract.PluginCatalogItem {
	result := make([]contract.PluginCatalogItem, len(plugins))
	for index, item := range plugins {
		// Keep only the localized catalog and preview data. Widget settings stay with the manager.
		var widgets []widget.Declaration
		for _, d := range item.Widgets {
			widgets = append(widgets, widget.Declaration{
				Id: d.Id, Name: d.Name, Description: d.Description, Template: d.Template,
				Title: d.Title, TitleIcon: d.TitleIcon, PreviewMetrics: slices.Clone(d.PreviewMetrics),
			})
		}
		result[index] = contract.PluginCatalogItem{
			Process: item.Process, HasDynamicSettings: item.HasDynamicSettings,
			ID: item.Id, Name: item.Name, NameEn: item.NameEn, Description: item.Description, DescriptionEn: item.DescriptionEn,
			Author: item.Author, Website: item.Website, Version: item.Version,
			Runtime: item.Runtime, Entry: item.Entry, PluginDirectory: item.PluginDirectory, Icon: item.Icon,
			ScreenshotURLs: append([]string(nil), item.ScreenshotUrls...), TriggerKeywords: append([]string(nil), item.TriggerKeywords...), RuntimeTriggerKeywords: append([]string(nil), item.RuntimeTriggerKeywords...),
			TriggerKeywordMetadata: cloneTriggerKeywordMetadata(item.TriggerKeywordMetadata),
			Commands:               append([]plugin.MetadataCommand(nil), item.Commands...), SupportedOS: append([]string(nil), item.SupportedOS...),
			Features: append([]plugin.MetadataFeature(nil), item.Features...), Permissions: item.Permissions,
			GrantedNetworkHosts:         append([]string(nil), item.GrantedNetworkHosts...),
			GrantedFilesystemPaths:      append([]string(nil), item.GrantedFilesystemPaths...),
			GrantedFilesystemWritePaths: append([]string(nil), item.GrantedFilesystemWritePaths...),
			AuthorizedDirectories:       append([]string(nil), item.AuthorizedDirectories...),
			Glances:                     append([]plugin.MetadataGlance(nil), item.Glances...),
			Widgets:                     widgets,
			IsSystem:                    item.IsSystem, IsInstalled: item.IsInstalled, IsDisable: item.IsDisable, IsUpgradable: item.IsUpgradable,
			Store:     item.Store,
			StarCount: item.StarCount, DownloadCount: item.DownloadCount, DateUpdated: item.DateUpdated,
			SettingDefinitions: item.SettingDefinitions,
			HasNativeSettings:  item.HasNativeSettings,
			Setting: contract.PluginSetting{
				Disabled: item.Setting.Disabled, TriggerKeywords: append([]string(nil), item.Setting.TriggerKeywords...), Settings: cloneStringMap(item.Setting.Settings),
			},
		}
	}
	return result
}

// OperatePlugin performs one plugin lifecycle action against core-owned managers.
func (s *CoreServices) OperatePlugin(ctx context.Context, sessionID string, pluginID string, operation contract.PluginOperation) error {
	ctx = uiServiceContext(ctx, sessionID)
	switch operation {
	case contract.PluginOperationInstall:
		manifest, exists := lo.Find(plugin.GetStoreManager().GetStorePluginManifests(ctx), func(item plugin.StorePluginManifest) bool {
			return item.Id == pluginID
		})
		if !exists {
			return fmt.Errorf("plugin %q not found in the store", pluginID)
		}
		if err := plugin.GetStoreManager().Install(ctx, manifest); err != nil {
			return fmt.Errorf("install plugin %q: %w", manifest.GetName(ctx), err)
		}
		return nil
	case contract.PluginOperationUninstall:
		instance, exists := findPluginInstance(pluginID)
		if !exists {
			return fmt.Errorf("plugin %q is not installed", pluginID)
		}
		if err := plugin.GetStoreManager().Uninstall(ctx, instance, false); err != nil {
			return fmt.Errorf("uninstall plugin %q: %w", pluginID, err)
		}
		return nil
	case contract.PluginOperationStop, contract.PluginOperationRestart:
		return plugin.GetPluginManager().ControlProcess(ctx, pluginID, operation == contract.PluginOperationRestart)
	case contract.PluginOperationEnable:
		return plugin.GetPluginManager().EnablePlugin(ctx, pluginID)
	case contract.PluginOperationDisable:
		return plugin.GetPluginManager().DisablePlugin(ctx, pluginID)
	default:
		return fmt.Errorf("unsupported plugin operation %q", operation)
	}
}

// OpenNativePluginSettings asks a compatibility plugin to open the settings window owned by its host.
func (s *CoreServices) OpenNativePluginSettings(ctx context.Context, sessionID string, pluginID string) error {
	ctx = uiServiceContext(ctx, sessionID)
	instance, exists := findPluginInstance(pluginID)
	if !exists {
		return fmt.Errorf("plugin %q is not installed", pluginID)
	}
	if instance.IsOfflineSuspended() {
		return network.ErrOffline
	}
	opener, ok := instance.Implementation().(settings.Native)
	if !ok || !opener.HasNativeSettings() {
		return fmt.Errorf("plugin %q does not open its own settings window", pluginID)
	}
	return opener.OpenNativeSettings(ctx)
}

// ExecutePluginSettingAction dispatches an explicit action owned by the plugin.
func (s *CoreServices) ExecutePluginSettingAction(ctx context.Context, sessionID string, pluginID string, actionID string) error {
	ctx = uiServiceContext(ctx, sessionID)
	instance, exists := findPluginInstance(pluginID)
	if !exists {
		return fmt.Errorf("plugin %q is not installed", pluginID)
	}
	if instance.IsOfflineSuspended() {
		return network.ErrOffline
	}
	handler, ok := instance.Implementation().(interface {
		HandleSettingAction(context.Context, string) error
	})
	if !ok {
		return fmt.Errorf("plugin %q does not support setting actions", pluginID)
	}
	return handler.HandleSettingAction(ctx, actionID)
}

// RevokePluginNetworkHost removes one user-approved custom network host from the plugin's ledger.
func (s *CoreServices) RevokePluginNetworkHost(ctx context.Context, sessionID string, pluginID string, host string) error {
	ctx = uiServiceContext(ctx, sessionID)
	_, err := plugin.GetPluginManager().RevokeNetworkHosts(ctx, pluginID, []string{host})
	return err
}

// RevokePluginFilesystemPath removes one user-approved custom filesystem path from the plugin's ledger.
func (s *CoreServices) RevokePluginFilesystemPath(ctx context.Context, sessionID string, pluginID string, path string) error {
	ctx = uiServiceContext(ctx, sessionID)
	_, err := plugin.GetPluginManager().RevokeFilesystemPaths(ctx, pluginID, []string{path})
	return err
}

// RevokePluginFilesystemWritePath removes one user-approved custom writable filesystem path from the plugin's write ledger.
func (s *CoreServices) RevokePluginFilesystemWritePath(ctx context.Context, sessionID string, pluginID string, path string) error {
	ctx = uiServiceContext(ctx, sessionID)
	_, err := plugin.GetPluginManager().RevokeFilesystemWritePaths(ctx, pluginID, []string{path})
	return err
}

// UpdatePluginSettings persists a deterministic batch of changes for one installed plugin.
func (s *CoreServices) UpdatePluginSettings(ctx context.Context, sessionID string, pluginID string, values map[string]string) error {
	ctx = uiServiceContext(ctx, sessionID)
	instance, exists := findPluginInstance(pluginID)
	if !exists {
		return fmt.Errorf("plugin %q is not installed", pluginID)
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := values[key]
		switch key {
		case "Disabled":
			var err error
			if value == "true" {
				err = plugin.GetPluginManager().DisablePlugin(ctx, pluginID)
			} else {
				err = plugin.GetPluginManager().EnablePlugin(ctx, pluginID)
			}
			if err != nil {
				return &contract.PluginSettingUpdateError{Key: key, Err: err}
			}
		case "wox.lifecycle.background", "wox.lifecycle.scheduled":
			allow, err := strconv.ParseBool(value)
			if err == nil {
				err = plugin.GetPluginManager().SetProcessPermission(ctx, pluginID, plugin.ProcessPermission(strings.TrimPrefix(key, "wox.lifecycle.")), allow)
			}
			if err != nil {
				return &contract.PluginSettingUpdateError{Key: key, Err: err}
			}
		case "AllowActionInjection":
			allow, err := strconv.ParseBool(value)
			if err == nil {
				err = instance.Setting.AllowActionInjection.Set(allow)
			}
			if err != nil {
				return &contract.PluginSettingUpdateError{Key: key, Err: err}
			}
			if launcher := plugin.GetPluginManager().GetUI(); launcher != nil {
				launcher.RefreshQuery(ctx, common.RefreshQueryOptions{PreserveSelectedIndex: true})
			}
		case "TriggerKeywords":
			keywords := strings.Split(value, ",")
			woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
			if woxSetting != nil && woxSetting.ResultBindings != nil {
				if err := plugin.ValidateTriggerKeywordsAgainstAliases(keywords, woxSetting.ResultBindings.Get()); err != nil {
					return &contract.PluginSettingUpdateError{Key: key, Err: err}
				}
			}
			if slices.Contains(keywords, "*") && !slices.Contains(instance.ConfiguredTriggerKeywords(), "*") {
				if err := plugin.GetPluginManager().ReviewWildcard(ctx, instance); err != nil {
					return &contract.PluginSettingUpdateError{Key: key, Err: err}
				}
			}
			if err := instance.Setting.TriggerKeywords.Set(keywords); err != nil {
				return &contract.PluginSettingUpdateError{Key: key, Err: err}
			}
		default:
			// System plugins can own settings whose persistence includes a coordinated workflow.
			if handler, ok := instance.Implementation().(interface {
				HandleSettingUpdate(context.Context, string, string) (bool, error)
			}); ok {
				handled, err := handler.HandleSettingUpdate(ctx, key, value)
				if err != nil {
					return &contract.PluginSettingUpdateError{Key: key, Err: err}
				}
				if handled {
					continue
				}
			}
			isPlatformSpecific := false
			for _, settingDefinition := range instance.Metadata.SettingDefinitions {
				if settingDefinition.Value != nil && settingDefinition.Value.GetKey() == key {
					isPlatformSpecific = settingDefinition.IsPlatformSpecific
					break
				}
			}
			result := instance.API.SetSetting(plugin.WithTrustedSettingWrite(ctx), plugin.SetSettingOption{Key: key, Value: value, PlatformSpecific: isPlatformSpecific})
			if !result.Success {
				return &contract.PluginSettingUpdateError{Key: key, Err: fmt.Errorf("%s", result.ErrMsg)}
			}
		}
	}
	return nil
}

func findPluginInstance(pluginID string) (*plugin.Instance, bool) {
	return lo.Find(plugin.GetPluginManager().GetPluginInstances(), func(item *plugin.Instance) bool {
		return item.Metadata.Id == pluginID
	})
}

// getInstalledPluginDTOs builds the legacy DTO catalog from current plugin instances.
func getInstalledPluginDTOs(ctx context.Context) ([]dto.PluginDto, error) {
	instances := plugin.GetPluginManager().GetPluginInstances()
	plugins := make([]dto.PluginDto, 0, len(instances))
	for _, instance := range instances {
		installedPlugin, err := convertPluginInstanceToDto(ctx, instance)
		if err != nil {
			return nil, err
		}
		plugins = append(plugins, installedPlugin)
	}
	return plugins, nil
}

// getStorePluginDTOs builds the legacy DTO catalog with installation state.
func getStorePluginDTOs(ctx context.Context) ([]dto.PluginDto, error) {
	manifests := plugin.GetStoreManager().GetStorePluginManifests(ctx)
	plugins := storeManifestDTOs(manifests)

	for index, storePlugin := range plugins {
		instance, installed := lo.Find(plugin.GetPluginManager().GetPluginInstances(), func(item *plugin.Instance) bool {
			return item.Metadata.Id == storePlugin.Id
		})
		if manifests[index].IconEmoji != "" {
			plugins[index].Icon = common.NewWoxImageEmoji(manifests[index].IconEmoji)
		} else if manifests[index].IconUrl != "" {
			plugins[index].Icon = common.NewWoxImageUrl(manifests[index].IconUrl)
		}
		plugins[index].IsInstalled = installed
		plugins[index].IsUpgradable = installed && plugin.IsVersionUpgradable(instance.Metadata.Version, manifests[index].Version)
		plugins[index].Name = manifests[index].GetName(ctx)
		plugins[index].NameEn = manifests[index].GetNameEn(ctx)
		plugins[index].Description = manifests[index].GetDescription(ctx)
		plugins[index].DescriptionEn = manifests[index].GetDescriptionEn(ctx)
		if installed {
			plugins[index].Widgets = instance.WidgetDeclarations(ctx)
		}
		if len(plugins[index].Widgets) == 0 {
			plugins[index].Widgets = manifests[index].WidgetDeclarations(ctx)
		}
		plugins[index] = convertPluginDto(ctx, plugins[index], instance)
	}
	return plugins, nil
}

// cloneStringMap isolates mutable plugin settings from core-owned maps.
func cloneStringMap(source map[string]string) map[string]string {
	if source == nil {
		return nil
	}
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func cloneTriggerKeywordMetadata(source map[string]plugin.TriggerKeywordDisplay) map[string]plugin.TriggerKeywordDisplay {
	if len(source) == 0 {
		return nil
	}
	result := make(map[string]plugin.TriggerKeywordDisplay, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

type dynamicPluginSettingsKey struct{}

// PluginSettingsDetail resolves dynamic fields only for the plugin selected in Settings.
func (s *CoreServices) PluginSettingsDetail(ctx context.Context, sessionID, id string) (contract.PluginCatalogItem, error) {
	ctx = uiServiceContext(ctx, sessionID)
	i, ok := findPluginInstance(id)
	if !ok {
		return contract.PluginCatalogItem{}, fmt.Errorf("unknown plugin %s", id)
	}
	if i.IsOfflineSuspended() {
		return contract.PluginCatalogItem{}, network.ErrOffline
	}
	done, err := plugin.GetPluginManager().UsePluginProcess(ctx, i)
	if err != nil {
		return contract.PluginCatalogItem{}, err
	}
	defer done()
	item, err := convertPluginInstanceToDto(context.WithValue(ctx, dynamicPluginSettingsKey{}, id), i)
	if err != nil {
		return contract.PluginCatalogItem{}, err
	}
	return pluginCatalogItems([]dto.PluginDto{item})[0], nil
}

// RuntimePluginProcesses aggregates localized per-plugin process samples and warm standby footprints.
func (s *CoreServices) RuntimePluginProcesses(ctx context.Context, sessionID string) (contract.RuntimeProcessSummary, error) {
	ctx = uiServiceContext(ctx, sessionID)
	manager := plugin.GetPluginManager()
	instances := manager.GetPluginInstances()
	summary := contract.RuntimeProcessSummary{Items: make([]contract.PluginProcessItem, 0, len(instances))}
	pinned := manager.PinnedProcessReasons(ctx)
	wakeups := manager.ProcessWakeups(ctx, instances)
	for _, i := range instances {
		status := localizedProcessStatus(ctx, i)
		if status == nil {
			continue
		}
		if status.IsRunning() {
			summary.RunningCount++
			summary.TotalBytes += status.MemoryBytes
			// Query-session pins come first so the tooltip leads with what the user sees.
			status.PinReasons = append(slices.Clone(pinned[i.Metadata.Id]), status.PinReasons...)
		}
		summary.Items = append(summary.Items, contract.PluginProcessItem{
			PluginID: i.Metadata.Id,
			Name:     i.GetName(ctx),
			Runtime:  i.Metadata.Runtime,
			Icon:     resolvePluginInstanceIcon(ctx, i),
			Disabled: i.Setting.Disabled.Get(),
			Snapshot: *status,
			Wakeups:  wakeups[i.Metadata.Id],
		})
	}
	for _, host := range plugin.AllHosts {
		pool, ok := host.(*plugin.ProcessPool)
		if !ok {
			continue
		}
		if pid := pool.ProcessID(); pid > 0 {
			summary.StandbyCount++
			if memory, err := processmemory.GetProcessMemoryBytes(pid); err == nil {
				summary.TotalBytes += memory
			}
		}
	}
	return summary, nil
}

// ControlPluginProcess stops or restarts a single isolated plugin process.
func (s *CoreServices) ControlPluginProcess(ctx context.Context, sessionID string, pluginID string, restart bool) error {
	return plugin.GetPluginManager().ControlProcess(uiServiceContext(ctx, sessionID), pluginID, restart)
}

// SetPluginProcessOnDemand revokes persistent lifecycle grants so an external plugin exits when idle.
func (s *CoreServices) SetPluginProcessOnDemand(ctx context.Context, sessionID string, pluginID string) error {
	return plugin.GetPluginManager().SetProcessPermission(uiServiceContext(ctx, sessionID), pluginID, plugin.PermissionOnDemand, true)
}

// Read the live plugin's attached volumes so an excluded drive is never shown
// as a locked, automatically indexed Settings row.
func (*CoreServices) IndexedVolumes() []string {
	manager := plugin.GetPluginManager()
	if manager == nil {
		return nil
	}
	instance := manager.GetPluginInstanceById(common.FileSearchPluginID)
	if instance == nil {
		return nil
	}
	if source, ok := instance.Plugin.(interface{ NativeVolumeRoots() []string }); ok {
		return source.NativeVolumeRoots()
	}
	return nil
}

// InstalledPluginTools reads the current registrations, including dynamic tools.
func (*CoreServices) InstalledPluginTools(ctx context.Context, pluginID string) []contract.PluginContribution {
	listed := plugin.GetPluginManager().ListPluginTools(ctx, nil, plugin.ListPluginToolsOption{PluginId: pluginID})
	tools := make([]contract.PluginContribution, 0, len(listed.Tools))
	for _, item := range listed.Tools {
		tools = append(tools, contract.PluginContribution{Name: item.Tool.Name, Description: item.Tool.Description})
	}
	return tools
}

func (*CoreServices) PluginDisplayName(ctx context.Context, id string) string {
	return plugin.ResolvePluginDisplayName(ctx, id)
}

// WatchPluginSettingPage shares the same page lifetime for local and remote Settings.
func (s *CoreServices) WatchPluginSettingPage(ctx context.Context, session, pluginID, key string, publish func(plugin.SettingPageFrame) bool) func() {
	return plugin.GetPluginManager().WatchSettingPage(uiServiceContext(ctx, session), session, pluginID, key, publish)
}

func (s *CoreServices) DispatchPluginSettingPageEvent(_ context.Context, session, pluginID string, event plugin.SettingPageEvent) error {
	return plugin.GetPluginManager().DispatchSettingPageEvent(session, pluginID, event)
}

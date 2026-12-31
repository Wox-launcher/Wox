package ui

import (
	"context"
	"fmt"
	"strconv"

	"wox/common"
	"wox/plugin"
	"wox/plugin/thirdparty/settings"
	"wox/setting"
	"wox/setting/definition"
	"wox/ui/dto"
	"wox/util"

	"github.com/samber/lo"
)

// pluginMetadataDTO maps metadata without dynamic method lookup, allowing the linker
// to discard unrelated exported methods. Slice fields retain their shallow-copy semantics.
func pluginMetadataDTO(metadata *plugin.Metadata) dto.PluginDto {
	return dto.PluginDto{
		Id: metadata.Id, Name: string(metadata.Name), Author: metadata.Author,
		Version: metadata.Version, MinWoxVersion: metadata.MinWoxVersion,
		Runtime: metadata.Runtime, Description: string(metadata.Description),
		Website: metadata.Website, Entry: metadata.Entry,
		TriggerKeywords: metadata.TriggerKeywords, Commands: metadata.Commands,
		SupportedOS: metadata.SupportedOS, Features: metadata.Features,
		Permissions: metadata.Permissions,
		Glances:     metadata.Glances, Widgets: metadata.Widgets, SettingDefinitions: metadata.SettingDefinitions,
	}
}

// storeManifestDTOs maps the store catalog while preserving non-nil empty results
// and shallow slice fields from the previous conversion.
func storeManifestDTOs(manifests []plugin.StorePluginManifest) []dto.PluginDto {
	plugins := make([]dto.PluginDto, len(manifests))
	for i, manifest := range manifests {
		plugins[i] = dto.PluginDto{
			Id: manifest.Id, Name: manifest.Name, Author: manifest.Author,
			Version: manifest.Version, MinWoxVersion: manifest.MinWoxVersion,
			Runtime: string(manifest.Runtime), Description: manifest.Description,
			Website: manifest.Website, ScreenshotUrls: manifest.ScreenshotUrls, TriggerKeywords: manifest.TriggerKeywords,
			SupportedOS: manifest.SupportedOS, Permissions: manifest.Permissions, Store: manifest.Store, StarCount: manifest.StarCount, DownloadCount: manifest.DownloadCount, DateUpdated: manifest.DateUpdated,
		}
	}
	return plugins
}

func convertPluginInstanceToDto(ctx context.Context, pluginInstance *plugin.Instance) (installedPlugin dto.PluginDto, err error) {
	installedPlugin = pluginMetadataDTO(&pluginInstance.Metadata)
	installedPlugin.Name = pluginInstance.GetName(ctx)
	installedPlugin.NameEn = pluginInstance.Metadata.GetNameEn(ctx)
	installedPlugin.Description = pluginInstance.GetDescription(ctx)
	installedPlugin.DescriptionEn = pluginInstance.Metadata.GetDescriptionEn(ctx)
	installedPlugin.IsSystem = pluginInstance.IsSystemPlugin
	installedPlugin.IsInstalled = true
	installedPlugin.IsDisable = pluginInstance.Setting.Disabled.Get()
	installedPlugin.TriggerKeywords = pluginInstance.ConfiguredTriggerKeywords()
	installedPlugin.RuntimeTriggerKeywords = pluginInstance.RuntimeOnlyTriggerKeywords()
	installedPlugin.Commands = pluginInstance.GetQueryCommands()
	installedPlugin.Glances = translatePluginGlances(ctx, pluginInstance)
	installedPlugin.Widgets = pluginInstance.WidgetDeclarations(ctx)

	storePlugin, storeErr := plugin.GetStoreManager().GetStorePluginManifestById(ctx, pluginInstance.Metadata.Id)
	if storeErr == nil {
		installedPlugin.StarCount = storePlugin.StarCount
		installedPlugin.DownloadCount = storePlugin.DownloadCount
		installedPlugin.DateUpdated = storePlugin.DateUpdated
		installedPlugin.Website = storePlugin.Website
		installedPlugin.ScreenshotUrls = storePlugin.ScreenshotUrls
		installedPlugin.IsUpgradable = plugin.IsVersionUpgradable(pluginInstance.Metadata.Version, storePlugin.Version)
	} else {
		installedPlugin.ScreenshotUrls = []string{}
		installedPlugin.IsUpgradable = false
	}

	installedPlugin.Icon = resolvePluginInstanceIcon(ctx, pluginInstance)
	if panel, ok := pluginInstance.Implementation().(settings.Native); ok {
		installedPlugin.HasNativeSettings = panel.HasNativeSettings()
	}
	return convertPluginDto(ctx, installedPlugin, pluginInstance), nil
}

func resolvePluginInstanceIcon(ctx context.Context, pluginInstance *plugin.Instance) common.WoxImage {
	icon, iconErr := common.ParseWoxImage(pluginInstance.Metadata.Icon)
	if iconErr != nil {
		icon = common.NewWoxImageBase64(`data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAADAAAAAwCAYAAABXAvmHAAAACXBIWXMAAAsTAAALEwEAmpwYAAAELUlEQVR4nO3ZW2xTdRwH8JPgkxE1XuKFQUe73rb1IriNyYOJvoiALRszvhqffHBLJjEx8Q0TlRiN0RiNrPd27boLY1wUFAQHyquJiTIYpefay7au2yiJG1/zb6Kx/ZfS055T1mS/5JtzXpr+Pufy//9P/gyzURulXIHp28Rp7H5eY/OSc6bRiiPNN9tBQs4bDsFrbN5/AQ2JANO3qRgx9dZ76I2vwingvsQhgHUK2NPQCKeAuOw7Mf72B1hPCEZu9bBrWE8IRm6RH60nBFMNQA3Eh6kVzCzzyOVu5I+HUyvqApREkOZxe5bKR+kVdQFKIcgVLwW4usyrD1ACcSsXKwm4lYvVB1Ar4r7fAWeNCPLClgIcruBFVhRQK4Jc8Vwulj/WZRQqh4i8+X5d5glGaYCDBzp/WYQ5KsJ98JDqCEZJgIO/g53nM9BHpXxMEQHuXnURjFIA0vyOHxfQMiIVxBgW4FIRwSgBcLB3YPt+DrqwWDKGEA9Xz7tlES/9nkPHuQyeP5/By3/crh9gf3wNlpMpaENC2egDHFwHSiBurqL78hLaJlNoPZaCeSIJ01gSu68sqw/YF1uDeTKF5qBQUXR+DkNFiOgbg7BOSBTAOJrIw1QD7J1dzf+Jxs/LitbL4qhjsAAROjAA67hEAQzRBLovLSkPePX6an6U2eblqorWE4en7xCFsIxJFEAfkcoiZANeufo3tMMitnq4qkIArZMp2E+k4H29COEcQPuoSAH0YQm7prPKAMhjsMXFVpUmN4f2qTRsp+dgPTUH21SyJKJtRKQALcNiSYRswLNH46gmTW4W7SfSsP8w/x/AcjIN6/EkvEWPU9AxgNaIQAF0IRFdF7O1AZ75Lg65aXKxsJxKw35mngIQlOVYoiTCHBYogDZQiJANePrbm5AT8uhYT8/hubPzdwW0HU/BMpGA5yCNMIV4CrDdL6DzQrY6wFPfxFBpSPOkabLEuBeAzAOWcYIonCcCr/XDFOQpQLOPIBblA578OoZKQprfcXYeO88tVAwg80D7mARPL40wBjgKoPHy8gFPfHUD90q++Z8W8usauQAyD7RFJbiLEfv7YfBztQMe/3IW5bLFzeYb7/g5UzXANJZE64gIdw+N0Hu52gCPfTGLu2Wrm0XHhQw6Ly7WDDCOJmCOiNQq1r+vHy0etnrAo59fR6mQcZ40Tr7GlAIYogmYhgVqFUsQOjdbHeCRz66hONt8HLqmF9E1nVUcoI9IMIUIYpBGuOLyAQ9/eg3/jybAo/tyFrsuZVUD6MMSjEGeQvj2vgMwLz4gC7D5yAy7+cgMSLYHBbzw2xK6f1Uf0DIswhDgMeQsRPAae0QW4sGP/9zz0Cd/seRTcfeVpboCdCEReh+PIUeNiHWx7dtsDxQibF6mkQpFCHLONOYGvM1Hmm+obd+NYhqg/gG2aOxED6eh5gAAAABJRU5ErkJggg==`)
	}
	return pluginInstance.ConvertIcon(ctx, icon)
}

func translatePluginGlances(ctx context.Context, pluginInstance *plugin.Instance) []plugin.MetadataGlance {
	glances := make([]plugin.MetadataGlance, 0, len(pluginInstance.Metadata.Glances))
	for _, glance := range pluginInstance.Metadata.Glances {
		// Settings consume translated metadata while plugin.json keeps its i18n keys.
		glance.Name = common.I18nString(pluginInstance.TranslateMetadataText(ctx, glance.Name))
		glance.Description = common.I18nString(pluginInstance.TranslateMetadataText(ctx, glance.Description))
		glances = append(glances, glance)
	}
	return glances
}

func convertPluginDto(ctx context.Context, pluginDto dto.PluginDto, pluginInstance *plugin.Instance) dto.PluginDto {
	if pluginInstance == nil {
		return pluginDto
	}

	logger.Debug(ctx, fmt.Sprintf("get plugin setting: %s", pluginInstance.GetName(ctx)))
	pluginDto.Process = localizedProcessStatus(ctx, pluginInstance)
	pluginDto.PluginDirectory = pluginInstance.PluginDirectory
	pluginDto.SettingDefinitions = lo.Filter(pluginInstance.Metadata.SettingDefinitions, func(item definition.PluginSettingDefinitionItem, _ int) bool {
		return !lo.Contains(item.DisabledInPlatforms, util.GetCurrentPlatform())
	})
	pluginDto.HasDynamicSettings = lo.ContainsBy(pluginDto.SettingDefinitions, func(d definition.PluginSettingDefinitionItem) bool {
		return d.Type == definition.PluginSettingDefinitionTypeDynamic
	})

	var removedKeys []string
	for i, settingDefinition := range pluginDto.SettingDefinitions {
		if settingDefinition.Type != definition.PluginSettingDefinitionTypeDynamic {
			continue
		}
		replaced := false
		hidden := false
		if pluginDto.Process != nil && ctx.Value(dynamicPluginSettingsKey{}) != pluginInstance.Metadata.Id {
			removedKeys = append(removedKeys, settingDefinition.Value.GetKey())
			continue
		}
		for _, callback := range pluginInstance.Callbacks().DynamicSettingCallbacks {
			newSettingDefinition := callback(ctx, settingDefinition.Value.GetKey())
			if newSettingDefinition.IsEmpty() {
				hidden = true
				continue
			}
			if newSettingDefinition.Value != nil && newSettingDefinition.Type != definition.PluginSettingDefinitionTypeDynamic {
				logger.Debug(ctx, fmt.Sprintf("dynamic setting replaced: %s(%s) -> %s(%s)", settingDefinition.Value.GetKey(), settingDefinition.Type, newSettingDefinition.Value.GetKey(), newSettingDefinition.Type))
				pluginDto.SettingDefinitions[i] = newSettingDefinition
				replaced = true
				break
			}
		}
		if !replaced {
			if !hidden {
				logger.Error(ctx, "dynamic setting not replaced")
			}
			removedKeys = append(removedKeys, settingDefinition.Value.GetKey())
		}
	}

	pluginDto.SettingDefinitions = lo.Filter(pluginDto.SettingDefinitions, func(item definition.PluginSettingDefinitionItem, _ int) bool {
		return item.Value == nil || !lo.Contains(removedKeys, item.Value.GetKey())
	})
	for i := range pluginDto.SettingDefinitions {
		if pluginDto.SettingDefinitions[i].Value != nil {
			pluginDto.SettingDefinitions[i].Value = pluginDto.SettingDefinitions[i].Value.Translate(pluginInstance.API.GetTranslation)
		}
	}

	nonDynamicSettings := make(map[string]string)
	resolveIcon := localAppIconResolver(ctx)
	for _, item := range pluginDto.SettingDefinitions {
		if item.Type != definition.PluginSettingDefinitionTypeWoxView && item.Value != nil {
			key := item.Value.GetKey()
			nonDynamicSettings[key] = setting.ResolveAppPickerIcons(pluginInstance.Metadata.Id, key, pluginInstance.API.GetSetting(ctx, key), resolveIcon)
		}
	}
	if s := pluginDto.Process; s != nil {
		nonDynamicSettings["wox.lifecycle.background"] = strconv.FormatBool(s.Policy.Background)
		if s.Mode == plugin.LifecycleScheduled {
			nonDynamicSettings["wox.lifecycle.scheduled"] = strconv.FormatBool(s.Policy.Scheduled)
		}
	}
	if allow := pluginInstance.Setting.AllowActionInjection; allow != nil && (!allow.Get() || plugin.GetPluginManager().HasRegisteredResultActions(pluginInstance.Metadata.Id)) {
		nonDynamicSettings["AllowActionInjection"] = strconv.FormatBool(allow.Get())
	}
	pluginDto.Setting = dto.PluginSettingDto{Disabled: pluginInstance.Setting.Disabled.Get(), TriggerKeywords: pluginInstance.Setting.TriggerKeywords.Get(), Settings: nonDynamicSettings}
	pluginDto.Features = pluginInstance.Metadata.Features
	pluginDto.Permissions = pluginInstance.Metadata.Permissions
	pluginDto.GrantedNetworkHosts = pluginInstance.GrantedNetworkHosts()
	pluginDto.GrantedFilesystemPaths = pluginInstance.GrantedFilesystemPaths()
	pluginDto.GrantedFilesystemWritePaths = pluginInstance.GrantedFilesystemWritePaths()
	pluginDto.AuthorizedDirectories = pluginInstance.AuthorizedDirectories()
	pluginDto.TriggerKeywords = pluginInstance.ConfiguredTriggerKeywords()
	pluginDto.RuntimeTriggerKeywords = pluginInstance.RuntimeOnlyTriggerKeywords()
	pluginDto.TriggerKeywordMetadata = resolveTriggerKeywordMetadata(ctx, pluginInstance, pluginDto.TriggerKeywords)
	pluginDto.Name = pluginInstance.GetName(ctx)
	pluginDto.Description = pluginInstance.GetDescription(ctx)
	pluginDto.Commands = pluginInstance.GetQueryCommands()
	return pluginDto
}

// resolveTriggerKeywordMetadata collects resolved per-trigger icons and descriptions for Settings.
func resolveTriggerKeywordMetadata(ctx context.Context, pluginInstance *plugin.Instance, keywords []string) map[string]plugin.TriggerKeywordDisplay {
	var metadata map[string]plugin.TriggerKeywordDisplay
	for _, keyword := range keywords {
		if keyword == "" || keyword == "*" {
			continue
		}
		display := pluginInstance.GetTriggerKeywordDisplay(ctx, keyword)
		if display.Icon.IsEmpty() && display.Description == "" {
			continue
		}
		if !display.Icon.IsEmpty() {
			display.Icon = pluginInstance.ConvertIcon(ctx, display.Icon)
		}
		if metadata == nil {
			metadata = make(map[string]plugin.TriggerKeywordDisplay)
		}
		metadata[keyword] = display
	}
	return metadata
}

// localizedProcessStatus is shared by catalog loads and periodic resource samples.
func localizedProcessStatus(ctx context.Context, i *plugin.Instance) *plugin.ProcessSnapshot {
	s := i.ProcessStatus()
	if s != nil && s.Reason != "" {
		s.Reason = i.TranslateMetadataText(ctx, common.I18nString(s.Reason))
	}
	return s
}

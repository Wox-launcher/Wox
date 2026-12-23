package dto

import (
	"wox/common"
	"wox/common/widget"
	"wox/plugin"
	"wox/setting/definition"
)

type PluginDto struct {
	Process                     *plugin.ProcessSnapshot
	HasDynamicSettings          bool
	Id                          string
	Name                        string
	NameEn                      string
	Author                      string
	Version                     string
	MinWoxVersion               string
	Runtime                     string
	Description                 string
	DescriptionEn               string
	Icon                        common.WoxImage
	Website                     string
	Entry                       string
	PluginDirectory             string // only available when plugin is installed
	ScreenshotUrls              []string
	TriggerKeywords             []string                                `json:"TriggerKeywords"` //User can add/update/delete trigger keywords
	RuntimeTriggerKeywords      []string                                `json:",omitempty"`
	TriggerKeywordMetadata      map[string]plugin.TriggerKeywordDisplay `json:",omitempty"`
	Commands                    []plugin.MetadataCommand
	SupportedOS                 []string
	SettingDefinitions          definition.PluginSettingDefinitions // only available when plugin is installed
	Setting                     PluginSettingDto                    // only available when plugin is installed
	Features                    []plugin.MetadataFeature            // only available when plugin is installed
	Permissions                 *plugin.MetadataPermissions         `json:",omitempty"`
	GrantedNetworkHosts         []string                            `json:",omitempty"`
	GrantedFilesystemPaths      []string                            `json:",omitempty"`
	GrantedFilesystemWritePaths []string                            `json:",omitempty"`
	AuthorizedDirectories       []string                            `json:",omitempty"`
	Glances                     []plugin.MetadataGlance
	Widgets                     []widget.Declaration
	IsSystem                    bool
	IsInstalled                 bool
	IsDisable                   bool // only available when plugin is installed
	IsUpgradable                bool
	Store                       string
	StarCount                   *int
	DownloadCount               *int
	DateUpdated                 string
	HasNativeSettings           bool
}

type PluginSettingDto struct {
	Disabled        bool
	TriggerKeywords []string
	Settings        map[string]string
}

type PluginQueryCommandDto struct {
	Command     string
	Description string
}

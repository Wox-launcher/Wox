package definition

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"wox/util"

	"github.com/tidwall/gjson"
)

type PluginSettingDefinitionType string

const (
	PluginSettingDefinitionTypeWoxView       PluginSettingDefinitionType = "woxview"
	PluginSettingDefinitionTypeHead          PluginSettingDefinitionType = "head"
	PluginSettingDefinitionTypeTextBox       PluginSettingDefinitionType = "textbox"
	PluginSettingDefinitionTypePassword      PluginSettingDefinitionType = "password"
	PluginSettingDefinitionTypeDirPath       PluginSettingDefinitionType = "dirPath"
	PluginSettingDefinitionTypeFilePath      PluginSettingDefinitionType = "filePath"
	PluginSettingDefinitionTypeCheckBox      PluginSettingDefinitionType = "checkbox"
	PluginSettingDefinitionTypeSelect        PluginSettingDefinitionType = "select"
	PluginSettingDefinitionTypeSelectAIModel PluginSettingDefinitionType = "selectAIModel"
	PluginSettingDefinitionTypeLabel         PluginSettingDefinitionType = "label"
	PluginSettingDefinitionTypeNewLine       PluginSettingDefinitionType = "newline"
	PluginSettingDefinitionTypeTable         PluginSettingDefinitionType = "table"

	PluginSettingDefinitionTypeHotkey PluginSettingDefinitionType = "hotkey"

	// Wox-internal setting types used by system plugins. These are not part
	// of the public plugin API and are rendered by dedicated UI widgets.
	PluginSettingDefinitionTypeOCRModel         PluginSettingDefinitionType = "ocrModel"
	PluginSettingDefinitionTypeStats            PluginSettingDefinitionType = "stats"
	PluginSettingDefinitionTypeFileIndexService PluginSettingDefinitionType = "fileIndexService"

	// dynamic setting will be replaced by the actual setting when retrieved.
	// The callback may return an empty PluginSettingDefinitionItem to hide it.
	// This is useful when the setting is dynamic. E.g. a list of plugins for select.
	// If user defines the dynamic setting, user should use api.
	PluginSettingDefinitionTypeDynamic PluginSettingDefinitionType = "dynamic"
)

type PluginSettingDefinitionValue interface {
	GetKey() string
	GetDefaultValue() string
	Translate(translator func(ctx context.Context, key string) string) PluginSettingDefinitionValue
}

type PluginSettingDefinitionItem struct {
	// LocalOnly is an in-process persistence policy, independent of the editor or runtime being active.
	LocalOnly           bool `json:"-"`
	Type                PluginSettingDefinitionType
	Value               PluginSettingDefinitionValue
	SearchAliases       []string // Additional stable terms indexed by the settings search.
	DisabledInPlatforms []util.Platform
	IsPlatformSpecific  bool // if true, this setting may be different in different platforms
}

// IsEmpty reports whether this item is the zero-value dynamic callback result.
func (n PluginSettingDefinitionItem) IsEmpty() bool {
	return n.Type == "" && n.Value == nil
}

// Deprecated: plugin-provided pixel styling is ignored when settings are loaded.
// Wox owns setting-page layout so third-party plugins cannot break visual consistency.
type PluginSettingValueStyle struct {
	PaddingLeft   int
	PaddingTop    int
	PaddingRight  int
	PaddingBottom int

	Width int
}

func (n *PluginSettingDefinitionItem) UnmarshalJSON(b []byte) error {
	value := gjson.GetBytes(b, "Type")
	if !value.Exists() {
		return errors.New("setting must have Type property")
	}
	n.IsPlatformSpecific = gjson.GetBytes(b, "IsPlatformSpecific").Bool()
	searchAliases := gjson.GetBytes(b, "SearchAliases")
	if searchAliases.Exists() {
		if err := json.Unmarshal([]byte(searchAliases.Raw), &n.SearchAliases); err != nil {
			return err
		}
	}

	contentResult := gjson.GetBytes(b, "Value")
	if value.String() != "newline" {
		if !contentResult.Exists() {
			return errors.New("setting type must have Value property")
		}
	}

	switch value.String() {
	case string(PluginSettingDefinitionTypeWoxView):
		var v PluginSettingValueWoxView
		if err := json.Unmarshal([]byte(contentResult.String()), &v); err != nil {
			return err
		}
		if strings.TrimSpace(v.Key) == "" || strings.TrimSpace(v.Label) == "" {
			return errors.New("woxview requires Key and Label")
		}
		switch v.Size {
		case "":
			v.Size = WoxViewSettingMedium
		case WoxViewSettingSmall, WoxViewSettingMedium, WoxViewSettingLarge:
		default:
			return errors.New("woxview Size must be small, medium or large")
		}
		n.Type, n.Value = PluginSettingDefinitionTypeWoxView, &v
	case "head":
		n.Type = PluginSettingDefinitionTypeHead
		var v PluginSettingValueHead
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "textbox":
		n.Type = PluginSettingDefinitionTypeTextBox
		var v PluginSettingValueTextBox
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "password":
		// Password fields share the textbox value shape. The launcher UI
		// renders them with masked, copy-protected input based on the
		// "password" type (see MaskProtectedText in ui/runtime).
		n.Type = PluginSettingDefinitionTypePassword
		var v PluginSettingValueTextBox
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "dirPath":
		n.Type = PluginSettingDefinitionTypeDirPath
		var v PluginSettingValueDirPath
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "filePath":
		n.Type = PluginSettingDefinitionTypeFilePath
		var v PluginSettingValueFilePath
		if err := json.Unmarshal([]byte(contentResult.String()), &v); err != nil {
			return err
		}
		n.Value = &v
	case "checkbox":
		n.Type = PluginSettingDefinitionTypeCheckBox
		var v PluginSettingValueCheckBox
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "select":
		n.Type = PluginSettingDefinitionTypeSelect
		var v PluginSettingValueSelect
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "label":
		n.Type = PluginSettingDefinitionTypeLabel
		var v PluginSettingValueLabel
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "newline":
		n.Type = PluginSettingDefinitionTypeNewLine
		n.Value = &PluginSettingValueNewLine{}
	case "table":
		n.Type = PluginSettingDefinitionTypeTable
		var v PluginSettingValueTable
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "selectAIModel":
		n.Type = PluginSettingDefinitionTypeSelectAIModel
		var v PluginSettingValueSelectAIModel
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "hotkey":
		n.Type = PluginSettingDefinitionTypeHotkey
		var v PluginSettingValueHotkey
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "ocrModel":
		n.Type = PluginSettingDefinitionTypeOCRModel
		var v PluginSettingValueOCRModel
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "stats":
		n.Type = PluginSettingDefinitionTypeStats
		var v PluginSettingValueStats
		unmarshalErr := json.Unmarshal([]byte(contentResult.String()), &v)
		if unmarshalErr != nil {
			return unmarshalErr
		}
		n.Value = &v
	case "fileIndexService":
		n.Type = PluginSettingDefinitionTypeFileIndexService
		var v PluginSettingValueService
		if err := json.Unmarshal([]byte(contentResult.String()), &v); err != nil {
			return err
		}
		n.Value = &v
	case "dynamic":
		// Third-party plugins declare a dynamic placeholder here; Wox replaces it
		// with the definition returned by the plugin's OnGetDynamicSetting callback.
		n.Type = PluginSettingDefinitionTypeDynamic
		var v PluginSettingValueDynamic
		if err := json.Unmarshal([]byte(contentResult.String()), &v); err != nil {
			return err
		}
		n.Value = &v
	default:
		return errors.New("unknown setting type: " + value.String())
	}

	return nil
}

type PluginSettingDefinitions []PluginSettingDefinitionItem

func (c PluginSettingDefinitions) ToMap() map[string]string {
	m := make(map[string]string)
	for _, item := range c {
		if item.Type != PluginSettingDefinitionTypeWoxView && item.Value != nil {
			m[item.Value.GetKey()] = item.Value.GetDefaultValue()
		}
	}
	return m
}

func (c PluginSettingDefinitions) GetDefaultValue(key string) (string, bool) {
	for _, item := range c {
		if item.Type != PluginSettingDefinitionTypeWoxView && item.Value != nil && item.Value.GetKey() == key {
			return item.Value.GetDefaultValue(), true
		}
	}

	return "", false
}

func (c PluginSettingDefinitions) GetAllDefaults() (settings *util.HashMap[string, string]) {
	settings = util.NewHashMap[string, string]()
	for _, item := range c {
		if item.Type != PluginSettingDefinitionTypeWoxView && item.Value != nil {
			settings.Store(item.Value.GetKey(), item.Value.GetDefaultValue())
		}
	}
	return
}

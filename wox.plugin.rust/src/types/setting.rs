use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::types::WoxImage;

/// Strongly-typed plugin setting definition item matching `wox.core/setting/definition`.
/// Returned by `WoxApi::on_get_dynamic_setting`. Use [`Self::empty`] to hide a dynamic setting,
/// or [`Self::from_raw`] to emit future or custom setting types not yet modeled here.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingDefinitionItem {
    #[serde(rename = "Type", skip_serializing_if = "String::is_empty")]
    pub setting_type: String,
    #[serde(rename = "Value", skip_serializing_if = "Option::is_none")]
    pub value: Option<Value>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub search_aliases: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub disabled_in_platforms: Vec<String>,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub is_platform_specific: bool,
}

impl PluginSettingDefinitionItem {
    /// Returns an empty definition that hides the dynamic setting placeholder.
    pub fn empty() -> Self {
        Self::default()
    }

    pub fn is_empty(&self) -> bool {
        self.setting_type.is_empty() && self.value.is_none()
    }

    /// Constructs a setting definition from an arbitrary JSON object containing `Type` and `Value`.
    pub fn from_raw(value: Value) -> Self {
        serde_json::from_value(value).unwrap_or_default()
    }

    pub fn head(value: PluginSettingValueHead) -> Self {
        Self::typed(PluginSettingDefinitionType::Head, value)
    }

    pub fn textbox(value: PluginSettingValueTextBox) -> Self {
        Self::typed(PluginSettingDefinitionType::TextBox, value)
    }

    pub fn password(value: PluginSettingValueTextBox) -> Self {
        Self::typed(PluginSettingDefinitionType::Password, value)
    }

    pub fn checkbox(value: PluginSettingValueCheckBox) -> Self {
        Self::typed(PluginSettingDefinitionType::CheckBox, value)
    }

    pub fn select(value: PluginSettingValueSelect) -> Self {
        Self::typed(PluginSettingDefinitionType::Select, value)
    }

    pub fn select_ai_model(value: PluginSettingValueSelectAIModel) -> Self {
        Self::typed(PluginSettingDefinitionType::SelectAIModel, value)
    }

    pub fn label(value: PluginSettingValueLabel) -> Self {
        Self::typed(PluginSettingDefinitionType::Label, value)
    }

    pub fn newline() -> Self {
        Self {
            setting_type: PluginSettingDefinitionType::NewLine.as_str().to_string(),
            value: Some(serde_json::json!({})),
            ..Default::default()
        }
    }

    pub fn dir_path(value: PluginSettingValueDirPath) -> Self {
        Self::typed(PluginSettingDefinitionType::DirPath, value)
    }

    pub fn file_path(value: PluginSettingValueFilePath) -> Self {
        Self::typed(PluginSettingDefinitionType::FilePath, value)
    }

    pub fn hotkey(value: PluginSettingValueHotkey) -> Self {
        Self::typed(PluginSettingDefinitionType::Hotkey, value)
    }

    pub fn table(value: PluginSettingValueTable) -> Self {
        Self::typed(PluginSettingDefinitionType::Table, value)
    }

    pub fn dynamic(value: PluginSettingValueDynamic) -> Self {
        Self::typed(PluginSettingDefinitionType::Dynamic, value)
    }

    pub fn platform_specific(mut self, platform_specific: bool) -> Self {
        self.is_platform_specific = platform_specific;
        self
    }

    pub fn search_aliases(mut self, aliases: Vec<String>) -> Self {
        self.search_aliases = aliases;
        self
    }

    pub fn disabled_in_platforms(mut self, platforms: Vec<String>) -> Self {
        self.disabled_in_platforms = platforms;
        self
    }

    fn typed<T: Serialize>(kind: PluginSettingDefinitionType, value: T) -> Self {
        Self {
            setting_type: kind.as_str().to_string(),
            value: serde_json::to_value(value).ok(),
            ..Default::default()
        }
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum PluginSettingDefinitionType {
    #[serde(rename = "head")]
    Head,
    #[serde(rename = "textbox")]
    TextBox,
    #[serde(rename = "password")]
    Password,
    #[serde(rename = "dirPath")]
    DirPath,
    #[serde(rename = "filePath")]
    FilePath,
    #[serde(rename = "checkbox")]
    CheckBox,
    #[serde(rename = "select")]
    Select,
    #[serde(rename = "selectAIModel")]
    SelectAIModel,
    #[serde(rename = "label")]
    Label,
    #[serde(rename = "newline")]
    NewLine,
    #[serde(rename = "table")]
    Table,
    #[serde(rename = "hotkey")]
    Hotkey,
    #[serde(rename = "woxview")]
    WoxView,
    #[serde(rename = "dynamic")]
    Dynamic,
}

impl PluginSettingDefinitionType {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Head => "head",
            Self::TextBox => "textbox",
            Self::Password => "password",
            Self::DirPath => "dirPath",
            Self::FilePath => "filePath",
            Self::CheckBox => "checkbox",
            Self::Select => "select",
            Self::SelectAIModel => "selectAIModel",
            Self::Label => "label",
            Self::NewLine => "newline",
            Self::Table => "table",
            Self::Hotkey => "hotkey",
            Self::WoxView => "woxview",
            Self::Dynamic => "dynamic",
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueHead {
    pub content: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueTextBox {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub suffix: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub max_lines: i32,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueCheckBox {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueSelectOption {
    pub label: String,
    pub value: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub is_select_all: bool,
}

impl PluginSettingValueSelectOption {
    pub fn new(label: impl Into<String>, value: impl Into<String>) -> Self {
        Self {
            label: label.into(),
            value: value.into(),
            icon: None,
            is_select_all: false,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueSelect {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub suffix: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub is_multi: bool,
    pub options: Vec<PluginSettingValueSelectOption>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub filterable: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueSelectAIModel {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueLabel {
    pub content: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueNewLine {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueDirPath {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueFilePath {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub extensions: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueHotkey {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
}

/// Preferred modal width, constrained by the available settings window.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum WoxViewSettingSize {
    Small,
    #[default]
    Medium,
    Large,
}

/// Manifest-only settings dialog entry for Wox 2.5.5 and later.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueWoxView {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub action_label: String,
    pub size: WoxViewSettingSize,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueDynamic {
    pub key: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueTableGroup {
    pub key: String,
    pub title: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub collapsed_by_default: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueTableColumn {
    pub key: String,
    pub label: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub width: i32,
    #[serde(rename = "Type")]
    pub column_type: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub extensions: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub validators: Vec<Value>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub select_options: Vec<PluginSettingValueSelectOption>,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub text_max_lines: i32,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub hide_in_table: bool,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub hide_in_update: bool,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub group: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginSettingValueTable {
    pub key: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub hotkey_identity_field: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub hotkey_disabled_field: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub title: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub tooltip: String,
    pub columns: Vec<PluginSettingValueTableColumn>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub sort_column_key: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub sort_order: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub search_column_key: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub max_height: i32,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub inline_table: bool,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub enable_search: bool,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub groups: Vec<PluginSettingValueTableGroup>,
}

fn is_zero_i32(v: &i32) -> bool {
    *v == 0
}

use serde::{Deserialize, Serialize};
use std::collections::HashMap;

use super::{deserialize_null_default, QueryResultActionType, WoxImage};

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListSettingsOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub prefix: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub cursor: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub limit: i32,
}

fn is_zero_i32(v: &i32) -> bool {
    *v == 0
}

impl ListSettingsOption {
    pub fn with_prefix(prefix: impl Into<String>) -> Self {
        Self {
            prefix: prefix.into(),
            ..Default::default()
        }
    }

    pub fn cursor(mut self, cursor: impl Into<String>) -> Self {
        self.cursor = cursor.into();
        self
    }

    pub fn limit(mut self, limit: i32) -> Self {
        self.limit = limit;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SettingEntry {
    pub key: String,
    pub value: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListSettingsResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub items: Vec<SettingEntry>,
    pub next_cursor: String,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SetSettingEdit {
    pub key: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub value: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub delete: bool,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub is_local: bool,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub platform_specific: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub expected_value: Option<String>,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub expect_missing: bool,
}

impl SetSettingEdit {
    pub fn upsert(key: impl Into<String>, value: impl Into<String>) -> Self {
        Self {
            key: key.into(),
            value: value.into(),
            ..Default::default()
        }
    }

    pub fn delete(key: impl Into<String>) -> Self {
        Self {
            key: key.into(),
            delete: true,
            ..Default::default()
        }
    }

    pub fn expected_value(mut self, expected: impl Into<String>) -> Self {
        self.expected_value = Some(expected.into());
        self
    }

    pub fn expect_missing(mut self, missing: bool) -> Self {
        self.expect_missing = missing;
        self
    }

    pub fn is_local(mut self, local: bool) -> Self {
        self.is_local = local;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SetSettingsOption {
    pub items: Vec<SetSettingEdit>,
}

impl SetSettingsOption {
    pub fn new(items: Vec<SetSettingEdit>) -> Self {
        Self { items }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SetSettingsResult {
    pub success: bool,
    pub conflict_key: String,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct MatchStringsOption {
    pub query: String,
    pub candidates: Vec<String>,
}

impl MatchStringsOption {
    pub fn new(query: impl Into<String>, candidates: Vec<String>) -> Self {
        Self {
            query: query.into(),
            candidates,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StringMatchResult {
    pub matched: bool,
    pub score: i64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct MatchStringsResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub matches: Vec<StringMatchResult>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginToolAnnotations {
    pub read_only: bool,
    pub destructive: bool,
    pub idempotent: bool,
    #[serde(rename = "RequiresUI")]
    pub requires_ui: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginToolDescriptor {
    pub name: String,
    pub description: String,
    #[serde(skip_serializing_if = "serde_json::Value::is_null")]
    pub input_schema: serde_json::Value,
    #[serde(skip_serializing_if = "serde_json::Value::is_null")]
    pub output_schema: serde_json::Value,
    pub annotations: PluginToolAnnotations,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RegisterPluginToolResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<super::PluginToolError>,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterPluginToolOption {
    pub name: String,
}

impl UnregisterPluginToolOption {
    pub fn new(name: impl Into<String>) -> Self {
        Self { name: name.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterPluginToolResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<super::PluginToolError>,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum ResultPayloadType {
    #[default]
    #[serde(rename = "text")]
    Text,
    #[serde(rename = "url")]
    Url,
    #[serde(rename = "file")]
    File,
    #[serde(rename = "directory")]
    Directory,
    #[serde(rename = "files")]
    Files,
    #[serde(rename = "image")]
    Image,
    #[serde(rename = "custom")]
    Custom,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResultPayload {
    #[serde(rename = "Type")]
    pub payload_type: ResultPayloadType,
    pub custom_type: String,
    pub text: String,
    #[serde(rename = "URL")]
    pub url: String,
    pub path: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub paths: Vec<String>,
    pub title: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub data: HashMap<String, serde_json::Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ResultActionMatcher {
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub types: Vec<ResultPayloadType>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub custom_types: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub file_extensions: Vec<String>,
    #[serde(rename = "URLSchemes", skip_serializing_if = "Vec::is_empty")]
    pub url_schemes: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub source_plugin_ids: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ResultActionDescriptor {
    pub id: String,
    #[serde(rename = "Type")]
    pub action_type: QueryResultActionType,
    pub name: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub search_aliases: Vec<String>,
    pub icon: WoxImage,
    pub prevent_hide_after_action: bool,
    pub matcher: ResultActionMatcher,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub form: Vec<serde_json::Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ResultActionSource {
    pub plugin_id: String,
    pub title: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ResultActionContext {
    pub payload: QueryResultPayload,
    pub source: ResultActionSource,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ResultFormActionContext {
    pub payload: QueryResultPayload,
    pub source: ResultActionSource,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub values: HashMap<String, String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RegisterResultActionResult {
    pub success: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterResultActionOption {
    pub id: String,
}

impl UnregisterResultActionOption {
    pub fn new(id: impl Into<String>) -> Self {
        Self { id: id.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterResultActionResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListPluginToolsOption {
    pub plugin_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginToolListItem {
    pub plugin_id: String,
    pub plugin_name: String,
    pub tool: PluginToolDescriptor,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListPluginToolsResult {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub tools: Vec<PluginToolListItem>,
    pub error: Option<super::PluginToolError>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct InvokePluginToolOption {
    pub plugin_id: String,
    pub name: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub arguments: serde_json::Map<String, serde_json::Value>,
}

pub type InvokePluginToolResult = super::InvokePluginToolHandlerResult;

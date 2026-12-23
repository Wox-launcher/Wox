use super::{deserialize_null_default, ContextData, WoxImage};
use serde::{Deserialize, Serialize};

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum GlanceRefreshReason {
    WindowShown,
    Interval,
    ManualRefresh,
    SettingsChanged,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GlanceRequest {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub ids: Vec<String>,
    pub reason: GlanceRefreshReason,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GlanceResponse {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub items: Vec<GlanceItem>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GlanceItem {
    pub id: String,
    pub text: String,
    pub icon: WoxImage,
    pub tooltip: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action: Option<GlanceAction>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GlanceAction {
    pub id: String,
    pub name: String,
    pub icon: WoxImage,
    pub prevent_hide_after_action: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GlanceActionContext {
    pub plugin_id: String,
    pub glance_id: String,
    pub action_id: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

use super::{deserialize_null_default, WoxImage};
use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "camelCase")]
pub struct ScreenshotOption {
    pub hide_annotation_toolbar: bool,
    pub auto_confirm: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ScreenshotResult {
    pub success: bool,
    pub screenshot_path: String,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum OsPermission {
    Microphone,
    #[default]
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub enum OsPermissionStatus {
    Granted,
    NotDetermined,
    Denied,
    Restricted,
    Unsupported,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OsPermissionOption {
    pub permission: OsPermission,
    pub reason: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OsPermissionResult {
    pub status: OsPermissionStatus,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetPluginInfoOption {
    pub plugin_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetPluginInfoResult {
    pub plugin_id: String,
    pub installed: bool,
    pub enabled: bool,
    pub ready: bool,
    pub name: String,
    pub version: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub trigger_keywords: Vec<String>,
    pub err_msg: String,
}

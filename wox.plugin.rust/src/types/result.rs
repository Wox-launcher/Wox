use super::deserialize_null_default;
use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RemoveResultOption {
    pub result_id: String,
    pub selected_result_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RemoveResultResult {
    pub success: bool,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum DragOutStatus {
    Success,
    Cancel,
    CancelInSource,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DragOutEvent {
    pub result_id: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub files: Vec<String>,
    pub status: DragOutStatus,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DragOutListenResult {
    pub success: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResultDragData {
    #[serde(rename = "Type")]
    pub drag_type: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub files: Vec<String>,
    pub prevent_hide_after_drag: bool,
}

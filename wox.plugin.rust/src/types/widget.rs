use serde::{Deserialize, Serialize};
use std::collections::HashMap;

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum WidgetGaugeStyle {
    Ring,
    Dial,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetRequest {
    pub instance_id: String,
    pub widget_id: String,
    pub settings: HashMap<String, String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct GetWidgetSnapshotsOption {
    pub reason: String,
    pub instances: Vec<WidgetRequest>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetMetric {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub style: Option<WidgetGaugeStyle>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unit: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub fraction: Option<f64>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetClock {
    pub elapsed_ms: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub duration_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub observed_at_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub running: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub countdown: Option<bool>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetAction {
    pub id: String,
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub toolbar_title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub search_aliases: Option<Vec<String>>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetItem {
    pub id: String,
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accessory: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action_id: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum WidgetListLayout {
    Rows,
    Tiles,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetStatus {
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetMedia {
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub cover: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub position: Option<WidgetClock>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub play_pause_action_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub previous_action_id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub next_action_id: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum WidgetTextTone {
    Positive,
    Negative,
    #[serde(other)]
    Neutral,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetTextSpan {
    pub text: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tone: Option<WidgetTextTone>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetChartPage {
    pub chart: serde_json::Value,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title_icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title_accessory: Option<Vec<WidgetTextSpan>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action_id: Option<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetSnapshot {
    pub instance_id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub updated_at_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title_icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title_accessory: Option<Vec<WidgetTextSpan>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stats: Option<Vec<WidgetMetric>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gauges: Option<Vec<WidgetMetric>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub chart: Option<serde_json::Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub charts: Option<Vec<serde_json::Value>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub chart_pages: Option<Vec<WidgetChartPage>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub list_layout: Option<WidgetListLayout>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub items: Option<Vec<WidgetItem>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub status: Option<WidgetStatus>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub timer: Option<WidgetClock>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub media: Option<WidgetMedia>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub actions: Option<Vec<WidgetAction>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct GetWidgetSnapshotsResult {
    pub snapshots: Vec<WidgetSnapshot>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RunWidgetActionOption {
    pub instance_id: String,
    pub widget_id: String,
    pub settings: HashMap<String, String>,
    pub action_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RunWidgetActionResult {
    pub success: bool,
}

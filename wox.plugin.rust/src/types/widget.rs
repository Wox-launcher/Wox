use super::deserialize_null_default;
use serde::{Deserialize, Serialize};
use std::collections::HashMap;

/// Widget artwork and text use a single color or one color per appearance.
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(untagged)]
pub enum WidgetColor {
    Value(String),
    Adaptive { light: String, dark: String },
}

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
    #[serde(default)]
    pub width: i32,
    #[serde(default, deserialize_with = "deserialize_null_default")]
    pub settings: HashMap<String, String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct GetWidgetSnapshotsOption {
    pub reason: String,
    #[serde(default, deserialize_with = "deserialize_null_default")]
    pub instances: Vec<WidgetRequest>,
}

/// Known host refresh reasons. The raw option stays available for newer hosts.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum WidgetReason {
    Open,
    Interval,
    Background,
    Manual,
    Resize,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum RefreshSurface {
    Homepage,
    Desktop,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RefreshWidget {
    #[serde(flatten)]
    pub request: WidgetRequest,
    pub surface: RefreshSurface,
    pub reason: WidgetReason,
}

/// Only scheduled work and required widgets may cause additional data requests.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RefreshOption {
    #[serde(default)]
    pub scheduled: bool,
    #[serde(default)]
    pub widgets: Vec<RefreshWidget>,
    #[serde(default)]
    pub candidates: Vec<RefreshWidget>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RefreshResult {
    pub snapshots: Vec<WidgetSnapshot>,
}

impl GetWidgetSnapshotsOption {
    pub fn refresh_reason(&self) -> Option<WidgetReason> {
        use serde::de::value::{Error, StrDeserializer};
        WidgetReason::deserialize(StrDeserializer::<Error>::new(&self.reason)).ok()
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetMetric {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon_tint: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub is_stale: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tooltip: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action_ids: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub style: Option<WidgetGaugeStyle>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub value: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub unit: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accessories: Option<Vec<WidgetTextSpan>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub fraction: Option<f64>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetClock {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ends_at_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub started_at_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub paused_at_ms: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle: Option<String>,
    #[serde(default)]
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
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle_color: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon_tint: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon_tooltip: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accessories: Option<Vec<WidgetTextSpan>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action_ids: Option<Vec<String>>,
    #[serde(default)]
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
    #[serde(skip_serializing_if = "Option::is_none")]
    pub app_icon: Option<String>,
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
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon_tint: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tooltip: Option<String>,
    #[serde(default)]
    pub text: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tone: Option<WidgetTextTone>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetTimedPoint {
    pub time: i64,
    pub value: Option<f64>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetLineSeries {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub color: Option<WidgetColor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub values: Option<Vec<Option<f64>>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub points: Option<Vec<WidgetTimedPoint>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub start: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub end: Option<i64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub min: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub reference_line: Option<f64>,
}

#[derive(Debug, Clone, Copy, Default, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum WidgetChartType {
    #[default]
    LineChart,
    BarChart,
    PieChart,
    ScatterChart,
}

/// Serialize with `serde_json::to_value` for the chart fields on snapshots and pages.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetChart {
    #[serde(rename = "type")]
    pub chart_type: WidgetChartType,
    #[serde(rename = "props", skip_serializing_if = "Option::is_none")]
    pub props: Option<serde_json::Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub series: Option<WidgetLineSeries>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub id: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub accessories: Option<Vec<WidgetTextSpan>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action_ids: Option<Vec<String>>,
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
    #[serde(skip_serializing_if = "Option::is_none")]
    pub empty_state: Option<WidgetEmptyState>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub card_action_ids: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub gauge_style: Option<WidgetGaugeStyle>,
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
    #[serde(default, deserialize_with = "deserialize_null_default")]
    pub snapshots: Vec<WidgetSnapshot>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RunWidgetActionOption {
    pub instance_id: String,
    pub widget_id: String,
    #[serde(default, deserialize_with = "deserialize_null_default")]
    pub settings: HashMap<String, String>,
    pub action_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct RunWidgetActionResult {
    pub success: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WidgetEmptyState {
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub subtitle: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon_tint: Option<WidgetColor>,
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn unified_refresh_preserves_each_surface_and_reason() {
        let request = json!({"Widgets":[{"InstanceId":"a","WidgetId":"x","Surface":"desktop",
            "Reason":"manual","Settings":{},"Width":6}], "Candidates":[]});
        let option: RefreshOption = serde_json::from_value(request).unwrap();
        assert!(!option.scheduled);
        assert_eq!(option.widgets[0].request.width, 6);
        assert_eq!(option.widgets[0].surface, RefreshSurface::Desktop);
        assert_eq!(option.widgets[0].reason, WidgetReason::Manual);
        let result = serde_json::to_value(RefreshResult::default()).unwrap();
        assert_eq!(result, json!({"Snapshots":[]}));
    }

    #[test]
    fn accepts_null_collections_and_preserves_typed_chart_wire_keys() {
        let option: GetWidgetSnapshotsOption =
            serde_json::from_value(json!({"Reason":"background","Instances":null})).unwrap();
        assert_eq!(option.refresh_reason(), Some(WidgetReason::Background));
        assert!(option.instances.is_empty());
        let chart = WidgetChart {
            series: Some(WidgetLineSeries {
                points: Some(vec![WidgetTimedPoint {
                    time: 12,
                    value: None,
                }]),
                ..Default::default()
            }),
            ..Default::default()
        };
        assert_eq!(
            serde_json::to_value(chart).unwrap(),
            json!({"type":"line-chart","Series":{"Points":[{"Time":12,"Value":null}]}})
        );
    }

    #[test]
    fn preserves_explicit_empty_action_scope_and_timer_deadlines() {
        let idle = json!({"InstanceId":"focus","CardActionIds":[],"EmptyState":{"Title":"Ready?","Subtitle":"Start a session","Icon":"relative:inbox.svg","IconTint":"$textSecondary"}});
        let snapshot: WidgetSnapshot = serde_json::from_value(idle.clone()).unwrap();
        assert_eq!(serde_json::to_value(snapshot).unwrap(), idle);

        let timer: WidgetClock =
            serde_json::from_value(json!({"EndsAtMs":12000,"PausedAtMs":2000})).unwrap();
        assert_eq!(timer.ends_at_ms, Some(12000));
        assert_eq!(timer.paused_at_ms, Some(2000));

        let color = json!({"light": "$success", "dark": "#86efac"});
        let metric: WidgetMetric = serde_json::from_value(json!({
            "Color": color,
            "Accessories": [{"Text": "+9.1%", "Tone": "positive"}]
        }))
        .unwrap();
        assert_eq!(serde_json::to_value(metric.color).unwrap(), color);
        let acc = metric.accessories.as_ref().unwrap();
        assert_eq!(acc.len(), 1);
        assert_eq!(acc[0].text, "+9.1%");
    }
}

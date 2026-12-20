use serde::{Deserialize, Serialize};

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WindowContentType {
    #[default]
    #[serde(rename = "woxview")]
    WoxView,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WindowPresentation {
    #[default]
    #[serde(rename = "")]
    Default,
    #[serde(rename = "overlay")]
    Overlay,
    #[serde(rename = "window")]
    Window,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WindowAnchor {
    #[default]
    #[serde(rename = "")]
    Default,
    #[serde(rename = "top-left")]
    TopLeft,
    #[serde(rename = "top-center")]
    TopCenter,
    #[serde(rename = "top-right")]
    TopRight,
    #[serde(rename = "left-center")]
    LeftCenter,
    #[serde(rename = "center")]
    Center,
    #[serde(rename = "right-center")]
    RightCenter,
    #[serde(rename = "bottom-left")]
    BottomLeft,
    #[serde(rename = "bottom-center")]
    BottomCenter,
    #[serde(rename = "bottom-right")]
    BottomRight,
    #[serde(rename = "cursor")]
    Cursor,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WindowEventType {
    #[default]
    #[serde(rename = "ready")]
    Ready,
    #[serde(rename = "error")]
    Error,
    #[serde(rename = "closed")]
    Closed,
    #[serde(rename = "woxview_event")]
    WoxViewEvent,
    #[serde(rename = "theme_changed")]
    ThemeChanged,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowBounds {
    pub x: f64,
    pub y: f64,
    pub width: f64,
    pub height: f64,
    #[serde(rename = "DisplayID", skip_serializing_if = "String::is_empty")]
    pub display_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowOptions {
    pub maximized: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub bounds: Option<WindowBounds>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub min_width: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub min_height: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub presentation: Option<WindowPresentation>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub width: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub height: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub anchor: Option<WindowAnchor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub offset_x: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub offset_y: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub topmost: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub focusable: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub resizable: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub movable: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub closable: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub hide_chrome: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drag_content: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub transparent: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub pass_through_transparent: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub close_on_blur: Option<bool>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowContent {
    #[serde(rename = "Type")]
    pub content_type: WindowContentType,
    pub data: String,
}

impl WindowContent {
    pub fn wox_view(data: impl Into<String>) -> Self {
        Self {
            content_type: WindowContentType::WoxView,
            data: data.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateWindowOption {
    pub content: WindowContent,
    pub window: WindowOptions,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateWindowResult {
    pub success: bool,
    pub err_msg: String,
    #[serde(rename = "WindowID")]
    pub window_id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowEvent {
    #[serde(rename = "Type")]
    pub event_type: WindowEventType,
    #[serde(rename = "WindowID")]
    pub window_id: String,
    #[serde(rename = "DocumentID")]
    pub document_id: String,
    pub data: serde_json::Value,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowShowOption {
    pub activate: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowHideOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowCloseOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowSetOptionsOption {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub bounds: Option<WindowBounds>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub min_width: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub min_height: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub width: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub height: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub anchor: Option<WindowAnchor>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub offset_x: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub offset_y: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub topmost: Option<bool>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub close_on_blur: Option<bool>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowContentSetOption {
    pub content: WindowContent,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowContentUpdateOption {
    pub data: String,
    #[serde(rename = "DocumentID", skip_serializing_if = "String::is_empty")]
    pub document_id: String,
    #[serde(skip_serializing_if = "is_zero_u64")]
    pub sequence: u64,
}

fn is_zero_u64(v: &u64) -> bool {
    *v == 0
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowContentCommandOption {
    #[serde(rename = "DocumentID", skip_serializing_if = "String::is_empty")]
    pub document_id: String,
    pub command: String,
    pub key: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowGetBoundsOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowGetBoundsResult {
    pub success: bool,
    pub err_msg: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub bounds: Option<WindowBounds>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restore_bounds: Option<WindowBounds>,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowSaveFileOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub title: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub default_file_name: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub extension: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub content: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub content_base64: String,
}

impl WindowSaveFileOption {
    pub fn new(
        title: impl Into<String>,
        default_file_name: impl Into<String>,
        extension: impl Into<String>,
    ) -> Self {
        Self {
            title: title.into(),
            default_file_name: default_file_name.into(),
            extension: extension.into(),
            ..Default::default()
        }
    }

    pub fn with_content(mut self, content: impl Into<String>) -> Self {
        self.content = content.into();
        self
    }

    pub fn with_content_base64(mut self, content_base64: impl Into<String>) -> Self {
        self.content_base64 = content_base64.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WindowSaveFileResult {
    pub success: bool,
    pub err_msg: String,
    pub path: String,
    pub cancelled: bool,
}

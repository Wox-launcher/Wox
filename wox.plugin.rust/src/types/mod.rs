pub mod ai;
pub mod glance;
pub mod system;
pub mod result;
pub mod widget;
pub use widget::*;
pub mod alarm;
pub mod audio;
pub mod fs;
pub mod hotkey;
pub mod http;
pub mod setting;
pub mod speech;
pub mod storage;
pub mod tools;
pub mod window;

use serde::{Deserialize, Deserializer, Serialize};
use std::collections::HashMap;
use std::fmt;

pub(crate) const JSON_CHUNK_BYTES: usize = 16 * 1024;

// serde_json scans a string for escapes before writing it. Feed large image and preview
// payloads in UTF-8 fragments so even an unbroken SVG path reaches the writer regularly.
fn serialize_payload_str<S: serde::Serializer>(
    text: &str,
    serializer: S,
) -> Result<S::Ok, S::Error> {
    if text.len() <= JSON_CHUNK_BYTES {
        return serializer.serialize_str(text);
    }
    struct Fragments<'a>(&'a str);
    impl fmt::Display for Fragments<'_> {
        fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
            let mut rest = self.0;
            while rest.len() > JSON_CHUNK_BYTES {
                let mut end = JSON_CHUNK_BYTES;
                while !rest.is_char_boundary(end) {
                    end -= 1;
                }
                let (chunk, tail) = rest.split_at(end);
                f.write_str(chunk)?;
                rest = tail;
            }
            f.write_str(rest)
        }
    }
    serializer.collect_str(&Fragments(text))
}

fn deserialize_null_default<'de, D, T>(deserializer: D) -> Result<T, D::Error>
where
    T: Default + Deserialize<'de>,
    D: Deserializer<'de>,
{
    let opt = Option::deserialize(deserializer)?;
    Ok(opt.unwrap_or_default())
}

pub use ai::*;
pub use alarm::*;
pub use glance::*;
pub use result::*;
pub use system::*;
pub use audio::*;
pub use fs::*;
pub use hotkey::*;
pub use http::*;
pub use setting::*;
pub use speech::*;
pub use storage::*;
pub use tools::*;
pub use window::*;

pub type ContextData = HashMap<String, String>;

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum QueryType {
    #[default]
    #[serde(rename = "input")]
    Input,
    #[serde(rename = "selection")]
    Selection,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum LogLevel {
    #[default]
    #[serde(rename = "Info")]
    Info,
    #[serde(rename = "Error")]
    Error,
    #[serde(rename = "Debug")]
    Debug,
    #[serde(rename = "Warning")]
    Warning,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum CopyType {
    #[default]
    #[serde(rename = "text")]
    PlainText,
    #[serde(rename = "image")]
    Image,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WoxImageType {
    #[default]
    #[serde(rename = "emoji")]
    Emoji,
    #[serde(rename = "url")]
    Url,
    #[serde(rename = "absolute")]
    AbsolutePath,
    #[serde(rename = "relative")]
    RelativePath,
    #[serde(rename = "base64")]
    Base64,
    #[serde(rename = "svg")]
    Svg,
    #[serde(rename = "theme")]
    Theme,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WoxImage {
    pub image_type: WoxImageType,
    #[serde(serialize_with = "serialize_payload_str")]
    pub image_data: String,
}

impl WoxImage {
    pub fn emoji(emoji: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::Emoji,
            image_data: emoji.into(),
        }
    }

    pub fn url(url: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::Url,
            image_data: url.into(),
        }
    }

    pub fn absolute_path(path: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::AbsolutePath,
            image_data: path.into(),
        }
    }

    pub fn relative_path(path: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::RelativePath,
            image_data: path.into(),
        }
    }

    pub fn svg(svg: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::Svg,
            image_data: svg.into(),
        }
    }

    pub fn theme(name: impl Into<String>) -> Self {
        Self {
            image_type: WoxImageType::Theme,
            image_data: name.into(),
        }
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum WoxPreviewType {
    #[default]
    #[serde(rename = "text")]
    Text,
    #[serde(rename = "markdown")]
    Markdown,
    #[serde(rename = "image")]
    Image,
    #[serde(rename = "url")]
    Url,
    #[serde(rename = "file")]
    File,
    #[serde(rename = "remote")]
    Remote,
    #[serde(rename = "terminal")]
    Terminal,
    #[serde(rename = "webview")]
    WebView,
    #[serde(rename = "woxview")]
    WoxView,
    #[serde(rename = "list")]
    List,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WoxPreviewTag {
    pub label: String,
    pub tooltip: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WoxPreview {
    pub preview_type: WoxPreviewType,
    #[serde(serialize_with = "serialize_payload_str")]
    pub preview_data: String,
    #[serde(rename = "WoxViewID", skip_serializing_if = "String::is_empty")]
    pub wox_view_id: String,
    #[serde(
        skip_serializing_if = "String::is_empty",
        serialize_with = "serialize_payload_str"
    )]
    pub preview_overlay_data: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub preview_tags: Vec<WoxPreviewTag>,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub preview_properties: HashMap<String, String>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub scroll_position: String,
}

impl WoxPreview {
    pub fn text(text: impl Into<String>) -> Self {
        Self {
            preview_type: WoxPreviewType::Text,
            preview_data: text.into(),
            ..Default::default()
        }
    }

    pub fn markdown(md: impl Into<String>) -> Self {
        Self {
            preview_type: WoxPreviewType::Markdown,
            preview_data: md.into(),
            ..Default::default()
        }
    }

    pub fn wox_view(document_id: impl Into<String>, data: impl Into<String>) -> Self {
        Self {
            preview_type: WoxPreviewType::WoxView,
            preview_data: data.into(),
            wox_view_id: document_id.into(),
            ..Default::default()
        }
    }

    pub fn image_raw(raw: impl Into<String>) -> Self {
        Self {
            preview_type: WoxPreviewType::Image,
            preview_data: raw.into(),
            ..Default::default()
        }
    }

    pub fn image(image: WoxImage) -> Self {
        let encoded = serde_json::to_string(&image).unwrap_or_default();
        Self {
            preview_type: WoxPreviewType::Image,
            preview_data: encoded,
            ..Default::default()
        }
    }

    pub fn with_overlay_image(mut self, image: WoxImage) -> Self {
        self.preview_overlay_data = serde_json::to_string(&image).unwrap_or_default();
        self
    }

    pub fn with_tags(mut self, tags: Vec<WoxPreviewTag>) -> Self {
        self.preview_tags = tags;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct InitParams {
    pub plugin_directory: String,
    pub background_allowed: bool,
    pub platform: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryEnv {
    pub active_window_title: String,
    pub active_window_pid: i32,
    pub active_window_icon: WoxImage,
    pub active_browser_url: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct Selection {
    #[serde(rename = "Type")]
    pub selection_type: String,
    pub text: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub file_paths: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryHintElement {
    pub id: String,
    pub kind: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub text: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub value: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub placeholder: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub required: bool,
}

impl QueryHintElement {
    pub fn text(id: impl Into<String>, text: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            kind: "text".to_string(),
            text: text.into(),
            ..Default::default()
        }
    }

    pub fn block(id: impl Into<String>, value: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            kind: "block".to_string(),
            value: value.into(),
            ..Default::default()
        }
    }
}

/// Wox chooses one theme-aware color for each semantic kind.
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum QueryHighlightKind {
    Keyword,
}

/// Paint a capture group of a Go regexp, or the entire match for group zero.
#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct QueryHighlight {
    pub pattern: String,
    #[serde(default)]
    pub group: usize,
    pub kind: QueryHighlightKind,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryHint {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub elements: Vec<QueryHintElement>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub highlights: Vec<QueryHighlight>,
}

impl QueryHint {
    pub fn new(elements: Vec<QueryHintElement>) -> Self {
        Self {
            elements,
            ..Default::default()
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct Query {
    pub id: String,
    pub session_id: String,
    #[serde(rename = "Type")]
    pub query_type: QueryType,
    pub raw_query: String,
    pub trigger_keyword: String,
    pub command: String,
    pub search: String,
    pub selection: Selection,
    pub query_hint: Option<QueryHint>,
    pub env: QueryEnv,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub refinements: HashMap<String, String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum QueryResultActionType {
    #[default]
    #[serde(rename = "execute")]
    Execute,
    #[serde(rename = "form")]
    Form,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum QueryResultTailType {
    #[default]
    #[serde(rename = "text")]
    Text,
    #[serde(rename = "image")]
    Image,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResultTail {
    pub id: String,
    #[serde(rename = "Type")]
    pub tail_type: QueryResultTailType,
    pub text: String,
    pub text_category: String,
    /// Optional #RRGGBB or #RRGGBBAA accent for text tails. Overrides text_category.
    #[serde(skip_serializing_if = "String::is_empty")]
    pub text_color: String,
    pub image: WoxImage,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image_width: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub image_height: Option<f64>,
    pub tooltip: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

impl QueryResultTail {
    pub fn text(text: impl Into<String>) -> Self {
        Self {
            tail_type: QueryResultTailType::Text,
            text: text.into(),
            ..Default::default()
        }
    }

    pub fn image(image: WoxImage) -> Self {
        Self {
            tail_type: QueryResultTailType::Image,
            image,
            ..Default::default()
        }
    }

    pub fn with_size(mut self, width: f64, height: f64) -> Self {
        self.image_width = Some(width);
        self.image_height = Some(height);
        self
    }

    pub fn with_tooltip(mut self, tooltip: impl Into<String>) -> Self {
        self.tooltip = tooltip.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResultAction {
    pub id: String,
    /// Opaque SDK binding echoed by Core when this result's action is dispatched.
    #[doc(hidden)]
    #[serde(skip_serializing_if = "String::is_empty")]
    pub host_callback_id: String,
    #[serde(rename = "Type")]
    pub action_type: QueryResultActionType,
    pub name: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub search_aliases: Vec<String>,
    pub icon: WoxImage,
    pub is_default: bool,
    pub prevent_hide_after_action: bool,
    pub show_in_toolbar: bool,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub hotkey: String,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub form: Vec<serde_json::Value>,
}

impl QueryResultAction {
    pub fn new(id: impl Into<String>, name: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            action_type: QueryResultActionType::Execute,
            name: name.into(),
            ..Default::default()
        }
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = icon;
        self
    }

    pub fn with_default(mut self, is_default: bool) -> Self {
        self.is_default = is_default;
        self
    }

    pub fn with_prevent_hide(mut self, prevent: bool) -> Self {
        self.prevent_hide_after_action = prevent;
        self
    }

    pub fn with_hotkey(mut self, hotkey: impl Into<String>) -> Self {
        self.hotkey = hotkey.into();
        self
    }

    pub fn with_context_data(mut self, data: ContextData) -> Self {
        self.context_data = data;
        self
    }

    pub fn with_form(mut self, form: Vec<serde_json::Value>) -> Self {
        self.form = form;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GridLayout {
    pub columns: i32,
    pub show_title: bool,
    pub item_padding: i32,
    pub item_margin: i32,
    pub aspect_ratio: f64,
}

impl GridLayout {
    pub fn new(columns: i32, aspect_ratio: f64) -> Self {
        Self {
            columns,
            aspect_ratio,
            item_margin: 6,
            ..Default::default()
        }
    }

    pub fn show_title(mut self, show: bool) -> Self {
        self.show_title = show;
        self
    }

    pub fn item_padding(mut self, padding: i32) -> Self {
        self.item_padding = padding;
        self
    }

    pub fn item_margin(mut self, margin: i32) -> Self {
        self.item_margin = margin;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryLayout {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub result_preview_width_ratio: Option<f64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub grid_layout: Option<GridLayout>,
}

impl QueryLayout {
    pub fn grid(mut self, grid: GridLayout) -> Self {
        self.grid_layout = Some(grid);
        self
    }

    pub fn preview_width_ratio(mut self, ratio: f64) -> Self {
        self.result_preview_width_ratio = Some(ratio);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResultRestore {
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub data: ContextData,
    #[serde(skip_serializing_if = "is_false")]
    pub dynamic: bool,
    #[serde(skip_serializing_if = "is_false")]
    pub exclude_from_homepage: bool,
}

impl QueryResultRestore {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn with_data(mut self, data: ContextData) -> Self {
        self.data = data;
        self
    }

    pub fn with_dynamic(mut self, dynamic: bool) -> Self {
        self.dynamic = dynamic;
        self
    }

    pub fn with_exclude_from_homepage(mut self, exclude: bool) -> Self {
        self.exclude_from_homepage = exclude;
        self
    }
}

fn is_false(v: &bool) -> bool {
    !*v
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drag_data: Option<QueryResultDragData>,
    pub id: String,
    pub title: String,
    pub sub_title: String,
    pub icon: WoxImage,
    pub icon_show_container: bool,
    pub preview: WoxPreview,
    pub score: i64,
    pub identity_key: String,
    pub group: String,
    pub group_score: i64,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub tails: Vec<QueryResultTail>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub actions: Vec<QueryResultAction>,
    #[serde(
        skip_serializing_if = "Vec::is_empty",
        deserialize_with = "deserialize_null_default"
    )]
    pub payloads: Vec<QueryResultPayload>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub restore: Option<QueryResultRestore>,
}

impl QueryResult {
    pub fn new(title: impl Into<String>) -> Self {
        Self {
            title: title.into(),
            ..Default::default()
        }
    }

    pub fn with_id(mut self, id: impl Into<String>) -> Self {
        self.id = id.into();
        self
    }

    pub fn with_subtitle(mut self, subtitle: impl Into<String>) -> Self {
        self.sub_title = subtitle.into();
        self
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = icon;
        self
    }

    pub fn with_preview(mut self, preview: WoxPreview) -> Self {
        self.preview = preview;
        self
    }

    pub fn with_score(mut self, score: i64) -> Self {
        self.score = score;
        self
    }

    pub fn with_identity_key(mut self, identity_key: impl Into<String>) -> Self {
        self.identity_key = identity_key.into();
        self
    }

    pub fn with_group(mut self, group: impl Into<String>, score: i64) -> Self {
        self.group = group.into();
        self.group_score = score;
        self
    }

    pub fn with_tails(mut self, tails: Vec<QueryResultTail>) -> Self {
        self.tails = tails;
        self
    }

    pub fn with_actions(mut self, actions: Vec<QueryResultAction>) -> Self {
        self.actions = actions;
        self
    }

    pub fn with_payloads(mut self, payloads: Vec<QueryResultPayload>) -> Self {
        self.payloads = payloads;
        self
    }

    pub fn with_restore(mut self, restore: QueryResultRestore) -> Self {
        self.restore = Some(restore);
        self
    }
}

/// Passive feedback for a finished, empty single-plugin query. Both strings accept i18n keys.
#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryEmptyState {
    pub title: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sub_title: Option<String>,
}

impl QueryEmptyState {
    pub fn new(title: impl Into<String>) -> Self {
        Self {
            title: title.into(),
            ..Default::default()
        }
    }

    pub fn with_subtitle(mut self, sub_title: impl Into<String>) -> Self {
        self.sub_title = Some(sub_title.into());
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryResponse {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub results: Vec<QueryResult>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub refinements: Vec<QueryRefinement>,
    pub layout: QueryLayout,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub plugin_preview: Option<WoxPreview>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub empty_state: Option<QueryEmptyState>,
}

impl QueryResponse {
    pub fn from_results(results: Vec<QueryResult>) -> Self {
        Self {
            results,
            ..Default::default()
        }
    }

    pub fn with_empty_state(mut self, state: QueryEmptyState) -> Self {
        self.empty_state = Some(state);
        self
    }

    pub fn with_layout(mut self, layout: QueryLayout) -> Self {
        self.layout = layout;
        self
    }

    pub fn with_plugin_preview(mut self, preview: WoxPreview) -> Self {
        self.plugin_preview = Some(preview);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ActionContext {
    pub result_id: String,
    pub action_id: String,
    pub result_action_id: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct FormActionContext {
    pub result_id: String,
    pub action_id: String,
    pub result_action_id: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub values: HashMap<String, String>,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CopyParams {
    #[serde(rename = "Type")]
    pub copy_type: CopyType,
    pub text: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub wox_image: Option<WoxImage>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetClipboardRevisionOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetClipboardRevisionResult {
    pub success: bool,
    pub supported: bool,
    pub revision: String,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum CopyIfUnchangedStatus {
    #[serde(rename = "written")]
    Written,
    #[serde(rename = "skipped_changed")]
    SkippedChanged,
    #[serde(rename = "skipped_unsupported")]
    SkippedUnsupported,
    #[default]
    #[serde(rename = "failed")]
    Failed,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CopyIfUnchangedOption {
    pub expected_revision: String,
    pub content: CopyParams,
}

impl CopyIfUnchangedOption {
    pub fn new(expected_revision: impl Into<String>, content: CopyParams) -> Self {
        Self {
            expected_revision: expected_revision.into(),
            content,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CopyIfUnchangedResult {
    pub success: bool,
    pub written: bool,
    pub status: CopyIfUnchangedStatus,
    pub new_revision: String,
    pub err_msg: String,
}

impl CopyParams {
    pub fn text(text: impl Into<String>) -> Self {
        Self {
            copy_type: CopyType::PlainText,
            text: text.into(),
            wox_image: None,
        }
    }

    pub fn image(image: WoxImage) -> Self {
        Self {
            copy_type: CopyType::Image,
            text: String::new(),
            wox_image: Some(image),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PasteOption {
    #[serde(rename = "Type")]
    pub copy_type: CopyType,
    pub text: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub wox_image: Option<WoxImage>,
}

impl PasteOption {
    pub fn text(text: impl Into<String>) -> Self {
        Self {
            copy_type: CopyType::PlainText,
            text: text.into(),
            wox_image: None,
        }
    }

    pub fn image(image: WoxImage) -> Self {
        Self {
            copy_type: CopyType::Image,
            text: String::new(),
            wox_image: Some(image),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PasteResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginQueryHotkey {
    pub name: String,
    pub hotkey: String,
    pub query: String,
    pub is_silent_execution: bool,
    pub disabled: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetTriggerKeywordsOption {}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetTriggerKeywordsResult {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub trigger_keywords: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RegisterTriggerKeywordOption {
    pub keyword: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub description: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub query_hint: Option<QueryHint>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub debounce_ms: Option<i32>,
}

impl RegisterTriggerKeywordOption {
    pub fn new(keyword: impl Into<String>) -> Self {
        Self {
            keyword: keyword.into(),
            ..Self::default()
        }
    }

    pub fn with_description(mut self, description: impl Into<String>) -> Self {
        self.description = Some(description.into());
        self
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = Some(icon);
        self
    }

    pub fn with_query_hint(mut self, hint: QueryHint) -> Self {
        self.query_hint = Some(hint);
        self
    }

    pub fn with_debounce_ms(mut self, debounce_ms: i32) -> Self {
        self.debounce_ms = Some(debounce_ms);
        self
    }
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RegisterTriggerKeywordResult {
    pub success: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterTriggerKeywordOption {
    pub keyword: String,
}

impl UnregisterTriggerKeywordOption {
    pub fn new(keyword: impl Into<String>) -> Self {
        Self {
            keyword: keyword.into(),
        }
    }
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UnregisterTriggerKeywordResult {
    pub success: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListQueryHotkeysOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListQueryHotkeysResult {
    pub success: bool,
    pub err_msg: String,
    pub hotkeys: Vec<PluginQueryHotkey>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ConfirmOption {
    pub title: String,
    pub message: String,
    pub confirm_label: String,
    pub cancel_label: String,
    pub destructive: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ConfirmResult {
    pub confirmed: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PromptQueryHotkeyOption {
    pub name: String,
    pub query: String,
    pub is_silent_execution: bool,
}

impl PromptQueryHotkeyOption {
    pub fn new(name: impl Into<String>, query: impl Into<String>) -> Self {
        Self {
            name: name.into(),
            query: query.into(),
            is_silent_execution: false,
        }
    }

    pub fn silent(mut self, silent: bool) -> Self {
        self.is_silent_execution = silent;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PromptQueryHotkeyResult {
    pub success: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SetSettingOption {
    #[serde(rename = "key")]
    pub key: String,
    #[serde(rename = "value")]
    pub value: String,
    #[serde(rename = "platformSpecific")]
    pub platform_specific: bool,
    #[serde(rename = "isLocal")]
    pub is_local: bool,
}

impl SetSettingOption {
    pub fn new(key: impl Into<String>, value: impl Into<String>) -> Self {
        Self {
            key: key.into(),
            value: value.into(),
            ..Default::default()
        }
    }

    pub fn platform_specific(mut self, enabled: bool) -> Self {
        self.platform_specific = enabled;
        self
    }

    pub fn is_local(mut self, enabled: bool) -> Self {
        self.is_local = enabled;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SetSettingResult {
    pub success: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ShowToastMsgOption {
    pub message: String,
    pub title: String,
    /// The SDK binds this callback when the notification is shown.
    #[serde(skip)]
    pub action: Option<ToastMsgAction>,
}

impl ShowToastMsgOption {
    pub fn new(message: impl Into<String>) -> Self {
        Self {
            message: message.into(),
            ..Default::default()
        }
    }

    pub fn title(mut self, title: impl Into<String>) -> Self {
        self.title = title.into();
        self
    }

    pub fn with_action(mut self, action: ToastMsgAction) -> Self {
        self.action = Some(action);
        self
    }
}

/// A notification button with a callback that can run once per shown toast.
#[derive(Clone)]
pub struct ToastMsgAction {
    pub name: String,
    pub context_data: ContextData,
    pub(crate) callback: crate::callback::ToastMsgHandler,
}

impl ToastMsgAction {
    pub fn new<F>(name: impl Into<String>, callback: F) -> Self
    where
        F: Fn(&crate::Context, &crate::WoxApi, ToastMsgActionContext) + Send + Sync + 'static,
    {
        Self {
            name: name.into(),
            context_data: ContextData::default(),
            callback: std::sync::Arc::new(callback),
        }
    }

    pub fn with_context_data(mut self, data: ContextData) -> Self {
        self.context_data = data;
        self
    }
}

impl std::fmt::Debug for ToastMsgAction {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ToastMsgAction")
            .field("name", &self.name)
            .field("context_data", &self.context_data)
            .finish_non_exhaustive()
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ToastMsgActionContext {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ShowToastMsgResult {
    pub success: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RefreshQueryParam {
    pub preserve_selected_index: bool,
    pub selected_result_id: String,
}

impl RefreshQueryParam {
    pub fn preserve_selected_index(mut self, preserve: bool) -> Self {
        self.preserve_selected_index = preserve;
        self
    }

    pub fn selected_result_id(mut self, id: impl Into<String>) -> Self {
        self.selected_result_id = id.into();
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum QueryRefinementType {
    #[default]
    #[serde(rename = "singleSelect")]
    SingleSelect,
    #[serde(rename = "multiSelect")]
    MultiSelect,
    #[serde(rename = "toggle")]
    Toggle,
    #[serde(rename = "sort")]
    Sort,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryRefinementOption {
    pub value: String,
    pub title: String,
    pub icon: WoxImage,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub keywords: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub count: Option<i64>,
}

impl QueryRefinementOption {
    pub fn new(value: impl Into<String>, title: impl Into<String>) -> Self {
        Self {
            value: value.into(),
            title: title.into(),
            ..Default::default()
        }
    }

    pub fn with_keywords(mut self, keywords: Vec<String>) -> Self {
        self.keywords = keywords;
        self
    }

    pub fn with_count(mut self, count: i64) -> Self {
        self.count = Some(count);
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct QueryRefinement {
    pub id: String,
    pub title: String,
    #[serde(rename = "Type")]
    pub refinement_type: QueryRefinementType,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub options: Vec<QueryRefinementOption>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub default_value: Vec<String>,
    pub hotkey: String,
    pub persist: bool,
}

impl QueryRefinement {
    pub fn single_select(
        id: impl Into<String>,
        title: impl Into<String>,
        options: Vec<QueryRefinementOption>,
    ) -> Self {
        Self {
            id: id.into(),
            title: title.into(),
            refinement_type: QueryRefinementType::SingleSelect,
            options,
            ..Default::default()
        }
    }

    pub fn multi_select(
        id: impl Into<String>,
        title: impl Into<String>,
        options: Vec<QueryRefinementOption>,
    ) -> Self {
        Self {
            id: id.into(),
            title: title.into(),
            refinement_type: QueryRefinementType::MultiSelect,
            options,
            ..Default::default()
        }
    }

    pub fn toggle(
        id: impl Into<String>,
        title: impl Into<String>,
        options: Vec<QueryRefinementOption>,
    ) -> Self {
        Self {
            id: id.into(),
            title: title.into(),
            refinement_type: QueryRefinementType::Toggle,
            options,
            ..Default::default()
        }
    }

    pub fn sort(
        id: impl Into<String>,
        title: impl Into<String>,
        options: Vec<QueryRefinementOption>,
    ) -> Self {
        Self {
            id: id.into(),
            title: title.into(),
            refinement_type: QueryRefinementType::Sort,
            options,
            ..Default::default()
        }
    }

    pub fn with_default_value(mut self, values: Vec<String>) -> Self {
        self.default_value = values;
        self
    }

    pub fn with_hotkey(mut self, hotkey: impl Into<String>) -> Self {
        self.hotkey = hotkey.into();
        self
    }

    pub fn with_persist(mut self, persist: bool) -> Self {
        self.persist = persist;
        self
    }
}

impl QueryResponse {
    pub fn with_refinements(mut self, refinements: Vec<QueryRefinement>) -> Self {
        self.refinements = refinements;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ToolbarMsg {
    pub id: String,
    pub title: String,
    pub icon: WoxImage,
    pub hide_icon: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub progress: Option<i32>,
    pub indeterminate: bool,
    pub is_persist: bool,
}

impl ToolbarMsg {
    pub fn new(id: impl Into<String>, title: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            title: title.into(),
            ..Default::default()
        }
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = icon;
        self
    }

    pub fn with_progress(mut self, progress: i32) -> Self {
        self.progress = Some(progress);
        self
    }

    pub fn with_indeterminate(mut self, indeterminate: bool) -> Self {
        self.indeterminate = indeterminate;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenUrlOption {
    #[serde(rename = "URL")]
    pub url: String,
}

impl OpenUrlOption {
    pub fn new(url: impl Into<String>) -> Self {
        Self { url: url.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenUrlResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct InvokePluginToolHandlerOption {
    #[serde(deserialize_with = "deserialize_null_default")]
    pub arguments: serde_json::Map<String, serde_json::Value>,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginToolError {
    pub code: String,
    pub message: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct InvokePluginToolHandlerResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub output: Option<serde_json::Map<String, serde_json::Value>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<PluginToolError>,
}

impl InvokePluginToolHandlerResult {
    pub fn ok(output: serde_json::Map<String, serde_json::Value>) -> Self {
        Self {
            output: Some(output),
            error: None,
        }
    }

    pub fn err(code: impl Into<String>, message: impl Into<String>) -> Self {
        Self {
            output: None,
            error: Some(PluginToolError {
                code: code.into(),
                message: message.into(),
            }),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WoxViewPreviewEvent {
    #[serde(rename = "Type", skip_serializing_if = "String::is_empty")]
    pub event_type: String,
    pub handler: String,
    pub args: serde_json::Value,
    pub key: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PlainQuery {
    pub query_id: String,
    pub query_type: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub query_hint: Option<QueryHint>,
    pub query_text: String,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub query_refinements: HashMap<String, String>,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
}

impl PlainQuery {
    pub fn input(query_text: impl Into<String>) -> Self {
        Self {
            query_type: "input".to_string(),
            query_text: query_text.into(),
            ..Default::default()
        }
    }

    pub fn with_query_hint(mut self, hint: QueryHint) -> Self {
        self.query_hint = Some(hint);
        self
    }

    pub fn with_context_data(mut self, data: ContextData) -> Self {
        self.context_data = data;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum AttentionActionType {
    #[default]
    #[serde(rename = "change_query")]
    ChangeQuery,
    #[serde(rename = "open_plugin_settings")]
    OpenPluginSettings,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct AttentionAction {
    #[serde(rename = "type")]
    pub action_type: AttentionActionType,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub query: String,
}

impl AttentionAction {
    pub fn change_query(query: impl Into<String>) -> Self {
        Self {
            action_type: AttentionActionType::ChangeQuery,
            query: query.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default)]
pub struct PushAttentionRequest {
    pub key: String,
    pub title: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub description: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub action: Option<AttentionAction>,
}

/// Use the same plugin-scoped key passed to push_attention.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct MarkAttentionReadOption {
    pub key: String,
}

/// Success includes items that are already read or absent.
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct MarkAttentionReadResult {
    pub success: bool,
}

impl PushAttentionRequest {
    pub fn new(key: impl Into<String>, title: impl Into<String>) -> Self {
        Self {
            key: key.into(),
            title: title.into(),
            ..Default::default()
        }
    }

    pub fn with_description(mut self, description: impl Into<String>) -> Self {
        self.description = description.into();
        self
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = Some(icon);
        self
    }

    pub fn with_action(mut self, action: AttentionAction) -> Self {
        self.action = Some(action);
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UpdatableResult {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub drag_data: Option<QueryResultDragData>,
    pub id: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sub_title: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub icon: Option<WoxImage>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub preview: Option<WoxPreview>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tails: Option<Vec<QueryResultTail>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub actions: Option<Vec<QueryResultAction>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub payloads: Option<Vec<QueryResultPayload>>,
}

impl UpdatableResult {
    pub fn new(id: impl Into<String>) -> Self {
        Self {
            id: id.into(),
            ..Default::default()
        }
    }

    pub fn with_title(mut self, title: impl Into<String>) -> Self {
        self.title = Some(title.into());
        self
    }

    pub fn with_subtitle(mut self, subtitle: impl Into<String>) -> Self {
        self.sub_title = Some(subtitle.into());
        self
    }

    pub fn with_icon(mut self, icon: WoxImage) -> Self {
        self.icon = Some(icon);
        self
    }

    pub fn with_preview(mut self, preview: WoxPreview) -> Self {
        self.preview = Some(preview);
        self
    }

    pub fn with_tails(mut self, tails: Vec<QueryResultTail>) -> Self {
        self.tails = Some(tails);
        self
    }

    pub fn with_actions(mut self, actions: Vec<QueryResultAction>) -> Self {
        self.actions = Some(actions);
        self
    }

    /// Pass an empty vector to remove existing payloads. Omitting the field preserves them.
    pub fn with_payloads(mut self, payloads: Vec<QueryResultPayload>) -> Self {
        self.payloads = Some(payloads);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetThemeColorsResult {
    pub background: String,
    pub text: String,
    pub secondary_text: String,
    pub border: String,
    pub accent: String,
    pub accent_text: String,
    pub selection: String,
    pub dark: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RestoreQueryResultRequest {
    pub identity_key: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub data: ContextData,
    pub title: String,
    pub sub_title: String,
    pub icon: WoxImage,
    pub env: QueryEnv,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct MRUData {
    #[serde(rename = "PluginID")]
    pub plugin_id: String,
    pub title: String,
    pub sub_title: String,
    pub icon: WoxImage,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub context_data: ContextData,
    pub env: QueryEnv,
    pub last_used: i64,
    pub use_count: i64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct ReadCacheOption {
    pub key: String,
}

impl ReadCacheOption {
    pub fn new(key: impl Into<String>) -> Self {
        Self { key: key.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadCacheResult {
    pub success: bool,
    pub found: bool,
    pub data: String,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct WriteCacheOption {
    pub key: String,
    pub data: String,
}

impl WriteCacheOption {
    pub fn new(key: impl Into<String>, data: impl Into<String>) -> Self {
        Self {
            key: key.into(),
            data: data.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WriteCacheResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct DeleteCacheOption {
    pub key: String,
}

impl DeleteCacheOption {
    pub fn new(key: impl Into<String>) -> Self {
        Self { key: key.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeleteCacheResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UpdatePluginPreviewOption {
    pub preview: WoxPreview,
}

impl UpdatePluginPreviewOption {
    pub fn new(preview: WoxPreview) -> Self {
        Self { preview }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UpdatePluginPreviewResult {
    pub success: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UpdatePluginPreviewDataOption {
    #[serde(rename = "WoxViewID")]
    pub wox_view_id: String,
    pub wox_view_node_key: String,
    pub wox_view_data: serde_json::Value,
}

impl UpdatePluginPreviewDataOption {
    pub fn new(
        wox_view_id: impl Into<String>,
        wox_view_node_key: impl Into<String>,
        wox_view_data: serde_json::Value,
    ) -> Self {
        Self {
            wox_view_id: wox_view_id.into(),
            wox_view_node_key: wox_view_node_key.into(),
            wox_view_data,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct UpdatePluginPreviewDataResult {
    pub success: bool,
}

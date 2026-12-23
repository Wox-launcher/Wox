use serde::{Deserialize, Deserializer, Serialize};

fn deserialize_null_default<'de, D, T>(deserializer: D) -> Result<T, D::Error>
where
    T: Default + Deserialize<'de>,
    D: Deserializer<'de>,
{
    let opt = Option::deserialize(deserializer)?;
    Ok(opt.unwrap_or_default())
}
use std::collections::HashMap;

#[non_exhaustive]
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum HttpFetchErrorCode {
    #[default]
    #[serde(rename = "")]
    None,
    #[serde(rename = "permission_denied")]
    PermissionDenied,
    #[serde(rename = "offline")]
    Offline,
    #[serde(rename = "invalid_url")]
    InvalidUrl,
    #[serde(rename = "invalid_option")]
    InvalidOption,
    #[serde(rename = "timeout")]
    Timeout,
    #[serde(rename = "canceled")]
    Canceled,
    #[serde(rename = "response_too_large")]
    ResponseTooLarge,
    #[serde(rename = "network_error")]
    NetworkError,
    #[serde(rename = "cache_write_error")]
    CacheWriteError,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpFetchOption {
    #[serde(rename = "URL")]
    pub url: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub method: String,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub headers: HashMap<String, String>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub body: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub body_base64: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub timeout_ms: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub follow_redirects: Option<bool>,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub max_response_bytes: i64,
    pub response_binary: bool,
    pub save_to_cache: bool,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub cache_key: String,
}

fn is_zero_i32(v: &i32) -> bool {
    *v == 0
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

impl HttpFetchOption {
    pub fn new(url: impl Into<String>) -> Self {
        Self {
            url: url.into(),
            ..Default::default()
        }
    }

    pub fn method(mut self, method: impl Into<String>) -> Self {
        self.method = method.into();
        self
    }

    pub fn header(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.headers.insert(key.into(), value.into());
        self
    }

    pub fn body(mut self, body: impl Into<String>) -> Self {
        self.body = body.into();
        self
    }

    pub fn body_base64(mut self, body_base64: impl Into<String>) -> Self {
        self.body_base64 = body_base64.into();
        self
    }

    pub fn timeout_ms(mut self, timeout_ms: i32) -> Self {
        self.timeout_ms = timeout_ms;
        self
    }

    pub fn follow_redirects(mut self, follow: bool) -> Self {
        self.follow_redirects = Some(follow);
        self
    }

    pub fn max_response_bytes(mut self, bytes: i64) -> Self {
        self.max_response_bytes = bytes;
        self
    }

    pub fn response_binary(mut self, binary: bool) -> Self {
        self.response_binary = binary;
        self
    }

    pub fn save_to_cache(mut self, save: bool) -> Self {
        self.save_to_cache = save;
        self
    }

    pub fn cache_key(mut self, key: impl Into<String>) -> Self {
        self.cache_key = key.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpFetchResult {
    pub success: bool,
    pub status_code: i32,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub headers: HashMap<String, String>,
    pub body: String,
    pub body_base64: String,
    pub cached_file_path: String,
    #[serde(rename = "FinalURL")]
    pub final_url: String,
    pub blocked_host: String,
    pub err_code: HttpFetchErrorCode,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpFetchBatchOption {
    /// Up to 128 requests share a 20 MiB budget for retained headers and bodies.
    pub requests: Vec<HttpFetchOption>,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub max_concurrency: i32,
}

impl HttpFetchBatchOption {
    pub fn new(requests: Vec<HttpFetchOption>) -> Self {
        Self {
            requests,
            ..Default::default()
        }
    }

    pub fn max_concurrency(mut self, max_concurrency: i32) -> Self {
        self.max_concurrency = max_concurrency;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpFetchBatchResult {
    pub success: bool,
    pub err_msg: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub results: Vec<HttpFetchResult>,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct NetworkPermissionRequestOption {
    pub hosts: Vec<String>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub reason: String,
}

impl NetworkPermissionRequestOption {
    pub fn new(hosts: Vec<String>) -> Self {
        Self {
            hosts,
            ..Default::default()
        }
    }

    pub fn with_reason(mut self, reason: impl Into<String>) -> Self {
        self.reason = reason.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct NetworkPermissionRequestResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_hosts: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub denied_hosts: Vec<String>,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListNetworkPermissionsOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListNetworkPermissionsResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub manifest_hosts: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_hosts: Vec<String>,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeNetworkPermissionOption {
    pub hosts: Vec<String>,
}

impl RevokeNetworkPermissionOption {
    pub fn new(hosts: Vec<String>) -> Self {
        Self { hosts }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeNetworkPermissionResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_hosts: Vec<String>,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum HttpRequestState {
    #[default]
    #[serde(rename = "pending")]
    Pending,
    #[serde(rename = "streaming")]
    Streaming,
    #[serde(rename = "completed")]
    Completed,
    #[serde(rename = "failed")]
    Failed,
    #[serde(rename = "canceled")]
    Canceled,
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum HttpRequestEventType {
    #[default]
    #[serde(rename = "headers")]
    Headers,
    #[serde(rename = "chunk")]
    Chunk,
    #[serde(rename = "completed")]
    Completed,
    #[serde(rename = "failed")]
    Failed,
    #[serde(rename = "canceled")]
    Canceled,
    #[serde(other)]
    Unknown,
}

impl HttpRequestEventType {
    pub fn is_terminal(self) -> bool {
        matches!(self, Self::Completed | Self::Failed | Self::Canceled)
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StartHttpRequestOption {
    #[serde(rename = "ID", skip_serializing_if = "String::is_empty")]
    pub id: String,
    #[serde(rename = "URL")]
    pub url: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub method: String,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    #[serde(deserialize_with = "deserialize_null_default")]
    pub headers: HashMap<String, String>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub body: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub body_base64: String,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub timeout_ms: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub follow_redirects: Option<bool>,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub max_response_bytes: i64,
    pub response_binary: bool,
    pub detached: bool,
}

impl StartHttpRequestOption {
    pub fn new(url: impl Into<String>) -> Self {
        Self {
            url: url.into(),
            ..Default::default()
        }
    }

    pub fn id(mut self, id: impl Into<String>) -> Self {
        self.id = id.into();
        self
    }

    pub fn method(mut self, method: impl Into<String>) -> Self {
        self.method = method.into();
        self
    }

    pub fn header(mut self, key: impl Into<String>, value: impl Into<String>) -> Self {
        self.headers.insert(key.into(), value.into());
        self
    }

    pub fn body(mut self, body: impl Into<String>) -> Self {
        self.body = body.into();
        self
    }

    pub fn body_base64(mut self, body_base64: impl Into<String>) -> Self {
        self.body_base64 = body_base64.into();
        self
    }

    pub fn timeout_ms(mut self, timeout_ms: i32) -> Self {
        self.timeout_ms = timeout_ms;
        self
    }

    pub fn follow_redirects(mut self, follow: bool) -> Self {
        self.follow_redirects = Some(follow);
        self
    }

    pub fn max_response_bytes(mut self, bytes: i64) -> Self {
        self.max_response_bytes = bytes;
        self
    }

    pub fn response_binary(mut self, binary: bool) -> Self {
        self.response_binary = binary;
        self
    }

    pub fn detached(mut self, detached: bool) -> Self {
        self.detached = detached;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpRequestStatus {
    #[serde(rename = "ID")]
    pub id: String,
    pub state: HttpRequestState,
    pub status_code: i32,
    #[serde(rename = "FinalURL")]
    pub final_url: String,
    pub bytes_received: i64,
    pub content_length: i64,
    pub blocked_host: String,
    pub err_code: HttpFetchErrorCode,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HttpRequestEvent {
    #[serde(rename = "ID")]
    pub id: String,
    #[serde(rename = "Type")]
    pub event_type: HttpRequestEventType,
    pub status_code: i32,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub headers: HashMap<String, String>,
    #[serde(rename = "FinalURL")]
    pub final_url: String,
    pub data: String,
    pub data_base64: String,
    pub bytes_received: i64,
    pub content_length: i64,
    pub blocked_host: String,
    pub err_code: HttpFetchErrorCode,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StartHttpRequestResult {
    pub success: bool,
    #[serde(rename = "ID")]
    pub id: String,
    pub already_running: bool,
    pub status: HttpRequestStatus,
    pub err_code: HttpFetchErrorCode,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CancelHttpRequestOption {
    #[serde(rename = "ID")]
    pub id: String,
}

impl CancelHttpRequestOption {
    pub fn new(id: impl Into<String>) -> Self {
        Self { id: id.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CancelHttpRequestResult {
    pub success: bool,
    pub canceled: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetHttpRequestStatusOption {
    #[serde(rename = "ID")]
    pub id: String,
}

impl GetHttpRequestStatusOption {
    pub fn new(id: impl Into<String>) -> Self {
        Self { id: id.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetHttpRequestStatusResult {
    pub success: bool,
    pub found: bool,
    pub status: HttpRequestStatus,
    pub err_msg: String,
}

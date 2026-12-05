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

use serde::{Deserialize, Serialize};
use std::collections::HashMap;

use super::deserialize_null_default;

// ---------------------------------------------------------------------------
// Plugin-scoped SQLite
//
// Databases live in the plugin's machine-local cache directory: they are NOT synced, stay on this
// machine only and MAY BE DELETED. Keep only rebuildable data; use the settings API for configuration.
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbStatement {
    #[serde(rename = "SQL")]
    pub sql: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub args: Vec<serde_json::Value>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub rows_args: Vec<Vec<serde_json::Value>>,
}

impl DbStatement {
    pub fn new(sql: impl Into<String>, args: Vec<serde_json::Value>) -> Self {
        Self {
            sql: sql.into(),
            args,
            rows_args: Vec::new(),
        }
    }

    /// Executes `sql` as one prepared statement across every row in `rows_args`.
    pub fn with_rows(sql: impl Into<String>, rows_args: Vec<Vec<serde_json::Value>>) -> Self {
        Self {
            sql: sql.into(),
            args: Vec::new(),
            rows_args,
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbExecOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub database: String,
    #[serde(rename = "SQL", skip_serializing_if = "String::is_empty")]
    pub sql: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub args: Vec<serde_json::Value>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub batch: Vec<DbStatement>,
}

impl DbExecOption {
    pub fn new(database: impl Into<String>, sql: impl Into<String>) -> Self {
        Self {
            database: database.into(),
            sql: sql.into(),
            ..Default::default()
        }
    }

    pub fn args(mut self, args: Vec<serde_json::Value>) -> Self {
        self.args = args;
        self
    }

    /// Runs every statement inside one transaction.
    pub fn batch(database: impl Into<String>, batch: Vec<DbStatement>) -> Self {
        Self {
            database: database.into(),
            batch,
            ..Default::default()
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbExecResult {
    pub success: bool,
    pub rows_affected: i64,
    pub last_insert_id: i64,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbQueryOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub database: String,
    #[serde(rename = "SQL")]
    pub sql: String,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub args: Vec<serde_json::Value>,
    #[serde(skip_serializing_if = "is_zero_usize")]
    pub max_rows: usize,
}

fn is_zero_usize(v: &usize) -> bool {
    *v == 0
}

impl DbQueryOption {
    pub fn new(database: impl Into<String>, sql: impl Into<String>) -> Self {
        Self {
            database: database.into(),
            sql: sql.into(),
            ..Default::default()
        }
    }

    pub fn args(mut self, args: Vec<serde_json::Value>) -> Self {
        self.args = args;
        self
    }

    pub fn max_rows(mut self, max_rows: usize) -> Self {
        self.max_rows = max_rows;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbQueryResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub columns: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub rows: Vec<Vec<serde_json::Value>>,
    pub truncated: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbDeleteOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub database: String,
}

impl DbDeleteOption {
    pub fn new(database: impl Into<String>) -> Self {
        Self {
            database: database.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbDeleteResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbRenameOption {
    pub from: String,
    pub to: String,
}

impl DbRenameOption {
    pub fn new(from: impl Into<String>, to: impl Into<String>) -> Self {
        Self {
            from: from.into(),
            to: to.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DbRenameResult {
    pub success: bool,
    pub err_msg: String,
}

// ---------------------------------------------------------------------------
// Background downloads
// ---------------------------------------------------------------------------

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum DownloadState {
    #[default]
    #[serde(rename = "pending")]
    Pending,
    #[serde(rename = "downloading")]
    Downloading,
    #[serde(rename = "verifying")]
    Verifying,
    #[serde(rename = "completed")]
    Completed,
    #[serde(rename = "failed")]
    Failed,
    #[serde(rename = "canceled")]
    Canceled,
    #[serde(other)]
    Unknown,
}

impl DownloadState {
    /// True once the job can make no further network progress.
    pub fn is_terminal(&self) -> bool {
        matches!(self, Self::Completed | Self::Failed | Self::Canceled)
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DownloadStatus {
    #[serde(rename = "ID")]
    pub id: String,
    pub state: DownloadState,
    pub bytes_done: i64,
    pub bytes_total: i64,
    pub cache_key: String,
    pub error: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StartDownloadOption {
    #[serde(rename = "ID")]
    pub id: String,
    #[serde(rename = "URL")]
    pub url: String,
    #[serde(rename = "FallbackURLs", skip_serializing_if = "Vec::is_empty")]
    pub fallback_urls: Vec<String>,
    #[serde(skip_serializing_if = "HashMap::is_empty")]
    pub headers: HashMap<String, String>,
    pub cache_key: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub integrity: String,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub max_bytes: i64,
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

impl StartDownloadOption {
    pub fn new(
        id: impl Into<String>,
        url: impl Into<String>,
        cache_key: impl Into<String>,
    ) -> Self {
        Self {
            id: id.into(),
            url: url.into(),
            cache_key: cache_key.into(),
            ..Default::default()
        }
    }

    pub fn fallback_url(mut self, url: impl Into<String>) -> Self {
        self.fallback_urls.push(url.into());
        self
    }

    pub fn integrity(mut self, integrity: impl Into<String>) -> Self {
        self.integrity = integrity.into();
        self
    }

    pub fn max_bytes(mut self, max_bytes: i64) -> Self {
        self.max_bytes = max_bytes;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StartDownloadResult {
    pub success: bool,
    pub job: DownloadStatus,
    pub already_running: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetDownloadStatusOption {
    #[serde(rename = "ID")]
    pub id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetDownloadStatusResult {
    pub success: bool,
    pub found: bool,
    pub job: DownloadStatus,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CancelDownloadOption {
    #[serde(rename = "ID")]
    pub id: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CancelDownloadResult {
    pub success: bool,
    pub canceled: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeleteDownloadCacheOption {
    pub cache_key: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeleteDownloadCacheResult {
    pub success: bool,
    pub err_msg: String,
}

// ---------------------------------------------------------------------------
// Archive streaming
// ---------------------------------------------------------------------------

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenArchiveOption {
    pub cache_key: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub prefix: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub suffix: String,
}

impl OpenArchiveOption {
    pub fn new(cache_key: impl Into<String>) -> Self {
        Self {
            cache_key: cache_key.into(),
            ..Default::default()
        }
    }

    pub fn suffix(mut self, suffix: impl Into<String>) -> Self {
        self.suffix = suffix.into();
        self
    }

    pub fn prefix(mut self, prefix: impl Into<String>) -> Self {
        self.prefix = prefix.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenArchiveResult {
    pub success: bool,
    pub handle: String,
    pub total_entries: i64,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadNextArchiveEntryOption {
    pub handle: String,
    #[serde(skip_serializing_if = "is_zero_usize")]
    pub max_bytes: usize,
    pub binary: bool,
}

impl ReadNextArchiveEntryOption {
    pub fn new(handle: impl Into<String>) -> Self {
        Self {
            handle: handle.into(),
            ..Default::default()
        }
    }

    pub fn max_bytes(mut self, max_bytes: usize) -> Self {
        self.max_bytes = max_bytes;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadNextArchiveEntryResult {
    pub success: bool,
    #[serde(rename = "EOF")]
    pub eof: bool,
    pub name: String,
    pub size: i64,
    pub data: String,
    pub data_base64: String,
    pub truncated: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CloseArchiveOption {
    pub handle: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CloseArchiveResult {
    pub success: bool,
    pub err_msg: String,
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn db_statement_with_rows_serializes_rows_args_without_args() {
        let stmt = DbStatement::with_rows(
            "INSERT INTO items (id, name) VALUES (?, ?)",
            vec![vec![json!(1), json!("a")], vec![json!(2), json!("b")]],
        );
        let value = serde_json::to_value(&stmt).expect("serialize DbStatement");
        assert_eq!(value["SQL"], json!("INSERT INTO items (id, name) VALUES (?, ?)"));
        assert!(value.get("Args").is_none());
        assert_eq!(
            value["RowsArgs"],
            json!([[1, "a"], [2, "b"]])
        );
    }

    #[test]
    fn read_next_archive_entry_result_ignores_unknown_raw_fields() {
        let parsed: ReadNextArchiveEntryResult = serde_json::from_value(json!({
            "Success": true,
            "Name": "icons.json",
            "Size": 42,
            "RawPtr": 1234,
            "RawLen": 42,
        }))
        .expect("deserialize ReadNextArchiveEntryResult");
        assert!(parsed.success);
        assert_eq!(parsed.name, "icons.json");
        assert_eq!(parsed.size, 42);
    }
}

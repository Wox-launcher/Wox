use serde::{Deserialize, Serialize};
use std::collections::HashMap;

use super::deserialize_null_default;

// ---------------------------------------------------------------------------
// Plugin-scoped SQLite
//
// Databases stay on this machine only (never synced): Scope::Cache (default) stores under the
// plugin cache directory and may be deleted; Scope::Data stores under the durable plugin data
// directory so it survives cache cleanup.
// ---------------------------------------------------------------------------

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum DbScope {
    #[default]
    #[serde(rename = "cache")]
    Cache,
    #[serde(rename = "data")]
    Data,
}

impl DbScope {
    fn is_cache(&self) -> bool {
        matches!(self, DbScope::Cache)
    }
}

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
    #[serde(skip_serializing_if = "DbScope::is_cache")]
    pub scope: DbScope,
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

    pub fn scope(mut self, scope: DbScope) -> Self {
        self.scope = scope;
        self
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
    #[serde(skip_serializing_if = "DbScope::is_cache")]
    pub scope: DbScope,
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

    pub fn scope(mut self, scope: DbScope) -> Self {
        self.scope = scope;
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
    #[serde(skip_serializing_if = "DbScope::is_cache")]
    pub scope: DbScope,
}

impl DbDeleteOption {
    pub fn new(database: impl Into<String>) -> Self {
        Self {
            database: database.into(),
            scope: DbScope::Cache,
        }
    }

    pub fn scope(mut self, scope: DbScope) -> Self {
        self.scope = scope;
        self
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
    #[serde(skip_serializing_if = "DbScope::is_cache")]
    pub scope: DbScope,
}

impl DbRenameOption {
    pub fn new(from: impl Into<String>, to: impl Into<String>) -> Self {
        Self {
            from: from.into(),
            to: to.into(),
            scope: DbScope::Cache,
        }
    }

    pub fn scope(mut self, scope: DbScope) -> Self {
        self.scope = scope;
        self
    }
}

// ---------------------------------------------------------------------------
// Plugin-private durable DataFolder files
// ---------------------------------------------------------------------------

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadDataFileOption {
    pub path: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub binary: bool,
}

impl ReadDataFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            binary: false,
        }
    }

    pub fn binary(mut self, binary: bool) -> Self {
        self.binary = binary;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadDataFileResult {
    pub success: bool,
    pub found: bool,
    pub data: String,
    pub data_base64: String,
    pub path: String,
    pub size: i64,
    pub err_msg: String,
}

fn is_false(value: &bool) -> bool {
    !*value
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WriteDataFileOption {
    pub path: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub data: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub data_base64: String,
    #[serde(skip_serializing_if = "is_false")]
    pub sync: bool,
}

impl WriteDataFileOption {
    pub fn text(path: impl Into<String>, data: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            data: data.into(),
            data_base64: String::new(),
            sync: false,
        }
    }

    pub fn base64(path: impl Into<String>, data_base64: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            data: String::new(),
            data_base64: data_base64.into(),
            sync: false,
        }
    }

    pub fn with_sync(mut self, sync: bool) -> Self {
        self.sync = sync;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WriteDataFileResult {
    pub success: bool,
    pub path: String,
    pub size: i64,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeleteDataFileOption {
    pub path: String,
}

impl DeleteDataFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeleteDataFileResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DataFileEntry {
    pub path: String,
    pub size: i64,
    pub mod_time_unix: i64,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListDataFilesOption {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub prefix: String,
}

impl ListDataFilesOption {
    pub fn with_prefix(prefix: impl Into<String>) -> Self {
        Self {
            prefix: prefix.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListDataFilesResult {
    pub success: bool,
    pub root_path: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub files: Vec<DataFileEntry>,
    pub truncated: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CopyFileToDataOption {
    pub source_path: String,
    pub dest_path: String,
    #[serde(skip_serializing_if = "is_false")]
    pub sync: bool,
}

impl CopyFileToDataOption {
    pub fn new(source_path: impl Into<String>, dest_path: impl Into<String>) -> Self {
        Self {
            source_path: source_path.into(),
            dest_path: dest_path.into(),
            sync: false,
        }
    }

    pub fn with_sync(mut self, sync: bool) -> Self {
        self.sync = sync;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CopyFileToDataResult {
    pub success: bool,
    pub path: String,
    pub size: i64,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct EnsureDataFileOption {
    pub path: String,
}

impl EnsureDataFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct EnsureDataFileResult {
    pub success: bool,
    pub found: bool,
    pub path: String,
    pub size: i64,
    pub sync_status: String,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SyncDataFileOption {
    pub path: String,
}

impl SyncDataFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct SyncDataFileResult {
    pub success: bool,
    pub path: String,
    pub size: i64,
    pub sync_status: String,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenDataFileOption {
    pub path: String,
    pub reveal: bool,
}

impl OpenDataFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            reveal: false,
        }
    }

    pub fn with_reveal(mut self, reveal: bool) -> Self {
        self.reveal = reveal;
        self
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenDataFileResult {
    pub success: bool,
    pub revealed: bool,
    pub err_msg: String,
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

    #[test]
    fn data_file_options_and_legacy_results_remain_backward_compatible() {
        let write_opt = WriteDataFileOption::text("notes/a.txt", "hello");
        assert!(!write_opt.sync);
        let copy_opt = CopyFileToDataOption::new("/tmp/a.png", "images/a.png");
        assert!(!copy_opt.sync);

        let parsed: ReadDataFileResult = serde_json::from_value(json!({
            "Success": true,
            "Found": true,
            "Data": "hello",
            "Path": "/tmp/a.txt",
            "Size": 5,
            "SyncStatus": "synced",
        }))
        .expect("deserialize ReadDataFileResult ignoring SyncStatus");
        assert!(parsed.success);
        assert!(parsed.found);
    }
}

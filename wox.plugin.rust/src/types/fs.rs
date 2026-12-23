use serde::{Deserialize, Serialize};

use super::deserialize_null_default;

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListDirOption {
    pub path: String,
}

impl ListDirOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DirEntry {
    pub name: String,
    pub path: String,
    pub is_dir: bool,
    pub is_symlink: bool,
    pub size: i64,
    pub mod_time_unix: i64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListDirResult {
    pub success: bool,
    pub path: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub entries: Vec<DirEntry>,
    pub truncated: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StatPathOption {
    pub path: String,
}

impl StatPathOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum FilesystemAccessMode {
    #[default]
    #[serde(rename = "read")]
    Read,
    #[serde(rename = "read_write")]
    ReadWrite,
}

#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum FilesystemGrantKind {
    #[default]
    #[serde(rename = "file")]
    File,
    #[serde(rename = "directory")]
    Directory,
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct FilesystemWriteGrant {
    pub path: String,
    pub kind: FilesystemGrantKind,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum FilesystemErrorCode {
    #[default]
    #[serde(rename = "")]
    None,
    #[serde(rename = "invalid_argument")]
    InvalidArgument,
    #[serde(rename = "permission_denied")]
    PermissionDenied,
    #[serde(rename = "invalid_path")]
    InvalidPath,
    #[serde(rename = "extension_denied")]
    ExtensionDenied,
    #[serde(rename = "protected_path")]
    ProtectedPath,
    #[serde(rename = "not_found")]
    NotFound,
    #[serde(rename = "already_exists")]
    AlreadyExists,
    #[serde(rename = "conflict")]
    Conflict,
    #[serde(rename = "too_large")]
    TooLarge,
    #[serde(rename = "unsupported")]
    Unsupported,
    #[serde(rename = "io_error")]
    IO,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct StatPathResult {
    pub success: bool,
    pub exists: bool,
    pub path: String,
    pub is_dir: bool,
    pub is_symlink: bool,
    pub size: i64,
    pub mod_time_unix: i64,
    pub mod_time_unix_milli: i64,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadFileOption {
    pub path: String,
    /// Optional byte offset to start reading from. Cannot be combined with `tail_bytes`.
    /// For chunked pagination of multi-byte UTF-8 text files, prefer `binary: true` and decode client-side.
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub offset: i64,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_bytes: Option<usize>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tail_bytes: Option<usize>,
    pub binary: bool,
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

impl ReadFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            ..Default::default()
        }
    }

    pub fn offset(mut self, offset: i64) -> Self {
        self.offset = offset;
        self
    }

    pub fn with_max_bytes(mut self, max_bytes: usize) -> Self {
        self.max_bytes = Some(max_bytes);
        self
    }

    pub fn with_tail_bytes(mut self, tail_bytes: usize) -> Self {
        self.tail_bytes = Some(tail_bytes);
        self
    }

    pub fn binary(mut self, binary: bool) -> Self {
        self.binary = binary;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadFileResult {
    pub success: bool,
    pub data: String,
    pub data_base64: String,
    pub size: i64,
    /// Byte offset immediately after the returned chunk for paginating with `ReadFileOption::offset`.
    pub next_offset: i64,
    /// True when the read reached the end of the file.
    #[serde(rename = "EOF")]
    pub eof: bool,
    pub version: String,
    pub mod_time_unix: i64,
    pub mod_time_unix_milli: i64,
    pub truncated: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenFolderOption {
    pub path: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub app: String,
}

impl OpenFolderOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            app: String::new(),
        }
    }

    pub fn with_app(path: impl Into<String>, app: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            app: app.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OpenFolderResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct FilesystemPermissionRequestOption {
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub paths: Vec<String>,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub reason: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access: Option<FilesystemAccessMode>,
}

impl FilesystemPermissionRequestOption {
    pub fn new(paths: Vec<String>, reason: impl Into<String>) -> Self {
        Self {
            paths,
            reason: reason.into(),
            access: None,
        }
    }

    pub fn with_access(mut self, access: FilesystemAccessMode) -> Self {
        self.access = Some(access);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct FilesystemPermissionRequestResult {
    pub success: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access: Option<FilesystemAccessMode>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_write_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub denied_paths: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListFilesystemPermissionsOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListFilesystemPermissionsResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub setting_directories: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_write_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub write_grants: Vec<FilesystemWriteGrant>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeFilesystemPermissionOption {
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub paths: Vec<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub access: Option<FilesystemAccessMode>,
}

impl RevokeFilesystemPermissionOption {
    pub fn new(paths: Vec<String>) -> Self {
        Self { paths, access: None }
    }

    pub fn with_access(mut self, access: FilesystemAccessMode) -> Self {
        self.access = Some(access);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeFilesystemPermissionResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_write_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub write_grants: Vec<FilesystemWriteGrant>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WriteFileOption {
    pub path: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data_base64: Option<String>,
    pub create_parents: bool,
    pub create_only: bool,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub expected_version: String,
}

impl WriteFileOption {
    pub fn text(path: impl Into<String>, data: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            data: Some(data.into()),
            ..Default::default()
        }
    }

    pub fn base64(path: impl Into<String>, data_base64: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            data_base64: Some(data_base64.into()),
            ..Default::default()
        }
    }

    pub fn create_parents(mut self, create_parents: bool) -> Self {
        self.create_parents = create_parents;
        self
    }

    pub fn create_only(mut self, create_only: bool) -> Self {
        self.create_only = create_only;
        self
    }

    pub fn with_expected_version(mut self, version: impl Into<String>) -> Self {
        self.expected_version = version.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct WriteFileResult {
    pub success: bool,
    pub path: String,
    pub size: i64,
    pub version: String,
    pub mod_time_unix: i64,
    pub mod_time_unix_milli: i64,
    pub conflict: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateDirOption {
    pub path: String,
    pub recursive: bool,
}

impl CreateDirOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            recursive: false,
        }
    }

    pub fn recursive(mut self, recursive: bool) -> Self {
        self.recursive = recursive;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateDirResult {
    pub success: bool,
    pub path: String,
    pub created: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct MovePathOption {
    pub source_path: String,
    pub dest_path: String,
    pub overwrite: bool,
    pub create_parents: bool,
}

impl MovePathOption {
    pub fn new(source_path: impl Into<String>, dest_path: impl Into<String>) -> Self {
        Self {
            source_path: source_path.into(),
            dest_path: dest_path.into(),
            ..Default::default()
        }
    }

    pub fn overwrite(mut self, overwrite: bool) -> Self {
        self.overwrite = overwrite;
        self
    }

    pub fn create_parents(mut self, create_parents: bool) -> Self {
        self.create_parents = create_parents;
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct MovePathResult {
    pub success: bool,
    pub path: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeletePathOption {
    pub path: String,
}

impl DeletePathOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct DeletePathResult {
    pub success: bool,
    pub path: String,
    pub trashed: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error_code: Option<FilesystemErrorCode>,
    pub err_msg: String,
}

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
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReadFileOption {
    pub path: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub max_bytes: Option<usize>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tail_bytes: Option<usize>,
    pub binary: bool,
}

impl ReadFileOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            ..Default::default()
        }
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
}

impl FilesystemPermissionRequestOption {
    pub fn new(paths: Vec<String>, reason: impl Into<String>) -> Self {
        Self {
            paths,
            reason: reason.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct FilesystemPermissionRequestResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_paths: Vec<String>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub denied_paths: Vec<String>,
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
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeFilesystemPermissionOption {
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub paths: Vec<String>,
}

impl RevokeFilesystemPermissionOption {
    pub fn new(paths: Vec<String>) -> Self {
        Self { paths }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct RevokeFilesystemPermissionResult {
    pub success: bool,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub granted_paths: Vec<String>,
    pub err_msg: String,
}

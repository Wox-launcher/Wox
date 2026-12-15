"""Durable plugin settings and per-plugin file storage."""

from dataclasses import dataclass, field
from enum import Enum


class DataFileSyncStatus(str, Enum):
    LOCAL_ONLY = "local_only"
    PENDING_UPLOAD = "pending_upload"
    SYNCED = "synced"
    CLOUD_ONLY = "cloud_only"
    SYNC_ERROR = "sync_error"


@dataclass
class ListSettingsOption:
    prefix: str = ""
    cursor: str = ""
    limit: int = 0


@dataclass
class StoredPluginSetting:
    key: str
    value: str
    is_local: bool


@dataclass
class ListSettingsResult:
    success: bool = False
    items: list[StoredPluginSetting] = field(default_factory=list)
    next_cursor: str = ""
    errmsg: str = ""


@dataclass
class PluginSettingEdit:
    key: str
    value: str = ""
    delete: bool = False
    platform_specific: bool = False
    is_local: bool = False
    expected_value: str | None = None
    expect_missing: bool = False

    def to_dict(self) -> dict:
        return {
            "Key": self.key,
            "Value": self.value,
            "Delete": self.delete,
            "PlatformSpecific": self.platform_specific,
            "IsLocal": self.is_local,
            "ExpectedValue": self.expected_value,
            "ExpectMissing": self.expect_missing,
        }


@dataclass
class SetSettingsOption:
    items: list[PluginSettingEdit]


@dataclass
class SetSettingsResult:
    success: bool = False
    conflict_key: str = ""
    errmsg: str = ""


@dataclass
class GetDataFolderOption:
    pass


@dataclass
class GetDataFolderResult:
    success: bool = False
    path: str = ""
    errmsg: str = ""


@dataclass
class ReadDataFileOption:
    path: str
    binary: bool = False


@dataclass
class ReadDataFileResult:
    success: bool = False
    found: bool = False
    data: str = ""
    data_base64: str = ""
    path: str = ""
    size: int = 0
    sync_status: str = ""
    errmsg: str = ""


@dataclass
class WriteDataFileOption:
    path: str
    data: str = ""
    data_base64: str = ""
    sync: bool = False


@dataclass
class WriteDataFileResult:
    success: bool = False
    path: str = ""
    size: int = 0
    sync_status: str = ""
    errmsg: str = ""


@dataclass
class DeleteDataFileOption:
    path: str


@dataclass
class DeleteDataFileResult:
    success: bool = False
    errmsg: str = ""


@dataclass
class DataFileEntry:
    path: str = ""
    size: int = 0
    mod_time_unix: int = 0
    sync_status: str = ""


@dataclass
class ListDataFilesOption:
    prefix: str = ""


@dataclass
class ListDataFilesResult:
    success: bool = False
    root_path: str = ""
    files: list[DataFileEntry] = field(default_factory=list)
    truncated: bool = False
    errmsg: str = ""


@dataclass
class CopyFileToDataOption:
    source_path: str
    dest_path: str
    sync: bool = False


@dataclass
class CopyFileToDataResult:
    success: bool = False
    path: str = ""
    size: int = 0
    sync_status: str = ""
    errmsg: str = ""


@dataclass
class EnsureDataFileOption:
    path: str


@dataclass
class EnsureDataFileResult:
    success: bool = False
    found: bool = False
    path: str = ""
    size: int = 0
    sync_status: str = ""
    errmsg: str = ""


@dataclass
class SyncDataFileOption:
    path: str


@dataclass
class SyncDataFileResult:
    success: bool = False
    path: str = ""
    size: int = 0
    sync_status: str = ""
    errmsg: str = ""


@dataclass
class OpenDataFileOption:
    path: str
    reveal: bool = False


@dataclass
class OpenDataFileResult:
    success: bool = False
    revealed: bool = False
    errmsg: str = ""

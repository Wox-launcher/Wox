"""Durable plugin settings and per-plugin file storage."""

from dataclasses import dataclass, field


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

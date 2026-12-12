"""Typed subjects and declarative actions offered on other plugins' results."""

from __future__ import annotations

import json
from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Awaitable, Callable, Literal

from .context import Context
from .image import WoxImage
from .setting import PluginSettingDefinitionItem


class ResultPayloadType(str, Enum):
    TEXT = "text"
    URL = "url"
    FILE = "file"
    DIRECTORY = "directory"
    FILES = "files"
    IMAGE = "image"
    CUSTOM = "custom"


@dataclass
class QueryResultPayload:
    type: ResultPayloadType
    custom_type: str = ""
    text: str = ""
    url: str = ""
    path: str = ""
    paths: list[str] = field(default_factory=list)
    title: str = ""
    data: dict[str, Any] = field(default_factory=dict)

    def to_dict(self) -> dict[str, Any]:
        return {
            k: v
            for k, v in {
                "Type": self.type,
                "CustomType": self.custom_type,
                "Text": self.text,
                "URL": self.url,
                "Path": self.path,
                "Paths": self.paths,
                "Title": self.title,
                "Data": self.data,
            }.items()
            if v
        }

    @classmethod
    def from_dict(cls, value: dict[str, Any]) -> QueryResultPayload:
        return cls(
            ResultPayloadType(value["Type"]),
            value.get("CustomType", ""),
            value.get("Text", ""),
            value.get("URL", ""),
            value.get("Path", ""),
            value.get("Paths") or [],
            value.get("Title", ""),
            value.get("Data") or {},
        )


@dataclass
class ResultActionMatcher:
    types: list[ResultPayloadType] = field(default_factory=list)
    custom_types: list[str] = field(default_factory=list)
    file_extensions: list[str] = field(default_factory=list)
    url_schemes: list[str] = field(default_factory=list)
    source_plugin_ids: list[str] = field(default_factory=list)

    def to_dict(self) -> dict[str, Any]:
        return {
            "Types": self.types,
            "CustomTypes": self.custom_types,
            "FileExtensions": self.file_extensions,
            "URLSchemes": self.url_schemes,
            "SourcePluginIds": self.source_plugin_ids,
        }


@dataclass
class ResultActionDescriptor:
    id: str
    name: str
    matcher: ResultActionMatcher
    type: Literal["execute", "form"] = "execute"
    icon: WoxImage | None = None
    search_aliases: list[str] = field(default_factory=list)
    prevent_hide_after_action: bool = False
    form: list[PluginSettingDefinitionItem] = field(default_factory=list)

    def to_dict(self) -> dict[str, Any]:
        return {
            "Id": self.id,
            "Type": self.type,
            "Name": self.name,
            "Matcher": self.matcher.to_dict(),
            "Icon": json.loads(self.icon.to_json()) if self.icon else None,
            "SearchAliases": self.search_aliases,
            "PreventHideAfterAction": self.prevent_hide_after_action,
            "Form": [item.to_dict() for item in self.form],
        }


@dataclass
class ResultActionSource:
    plugin_id: str
    title: str


@dataclass
class ResultActionContext:
    payload: QueryResultPayload
    source: ResultActionSource

    @classmethod
    def from_dict(cls, value: dict[str, Any]) -> ResultActionContext:
        source = value["Source"]
        return cls(QueryResultPayload.from_dict(value["Payload"]), ResultActionSource(source["PluginId"], source["Title"]))


@dataclass
class ResultFormActionContext(ResultActionContext):
    values: dict[str, str] = field(default_factory=dict)

    @classmethod
    def from_dict(cls, value: dict[str, Any]) -> ResultFormActionContext:
        subject = ResultActionContext.from_dict(value)
        return cls(subject.payload, subject.source, value.get("Values") or {})


@dataclass
class RegisterResultActionOption:
    action: ResultActionDescriptor
    handler: Callable[[Context, ResultActionContext], Awaitable[None] | None] | None = None
    on_submit: Callable[[Context, ResultFormActionContext], Awaitable[None] | None] | None = None


@dataclass
class RegisterResultActionResult:
    success: bool = False
    err_msg: str = ""


@dataclass
class UnregisterResultActionOption:
    id: str


@dataclass
class UnregisterResultActionResult:
    success: bool = False
    err_msg: str = ""

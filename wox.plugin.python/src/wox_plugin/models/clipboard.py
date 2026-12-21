"""Conditional clipboard write models matching Core's clipboard revision contract."""

from dataclasses import dataclass
from enum import Enum
from typing import Any, Dict

from .query import CopyParams


class CopyIfUnchangedStatus(str, Enum):
    WRITTEN = "written"
    SKIPPED_CHANGED = "skipped_changed"
    SKIPPED_UNSUPPORTED = "skipped_unsupported"
    FAILED = "failed"


@dataclass
class GetClipboardRevisionOption:
    def to_dict(self) -> Dict[str, Any]:
        return {}


@dataclass
class GetClipboardRevisionResult:
    success: bool
    supported: bool = False
    revision: str = ""
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "GetClipboardRevisionResult":
        return cls(
            success=bool(data.get("Success", False)),
            supported=bool(data.get("Supported", False)),
            revision=str(data.get("Revision", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class CopyIfUnchangedOption:
    expected_revision: str
    content: CopyParams

    def to_dict(self) -> Dict[str, Any]:
        content_dict: Dict[str, Any] = {
            "Type": self.content.type.value if isinstance(self.content.type, Enum) else str(self.content.type),
            "Text": self.content.text or "",
        }
        if self.content.wox_image is not None:
            content_dict["WoxImage"] = (
                self.content.wox_image.to_dict()
                if hasattr(self.content.wox_image, "to_dict")
                else self.content.wox_image
            )
        return {
            "ExpectedRevision": self.expected_revision,
            "Content": content_dict,
        }


@dataclass
class CopyIfUnchangedResult:
    success: bool
    written: bool = False
    status: str = ""
    new_revision: str = ""
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "CopyIfUnchangedResult":
        return cls(
            success=bool(data.get("Success", False)),
            written=bool(data.get("Written", False)),
            status=str(data.get("Status", "") or ""),
            new_revision=str(data.get("NewRevision", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )

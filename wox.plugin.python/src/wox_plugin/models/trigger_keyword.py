"""Effective trigger keywords and runtime registration with optional input hints."""

from dataclasses import dataclass, field
from typing import Any, Optional

from .image import WoxImage
from .query_hint import QueryHint


@dataclass
class GetTriggerKeywordsOption:
    def to_dict(self) -> dict[str, Any]:
        return {}


@dataclass
class GetTriggerKeywordsResult:
    """Effective triggers in configured order, including user overrides, runtime registrations, and '*'."""

    trigger_keywords: list[str] = field(default_factory=list)

    @classmethod
    def from_dict(cls, data: dict[str, Any]) -> "GetTriggerKeywordsResult":
        return cls(trigger_keywords=list(data.get("TriggerKeywords") or []))


@dataclass
class RegisterTriggerKeywordOption:
    keyword: str
    query_hint: Optional[QueryHint] = None
    # None inherits the metadata trigger/plugin default; zero runs immediately.
    debounce_ms: Optional[int] = None
    description: Optional[str] = None
    icon: Optional[WoxImage] = None

    def to_dict(self) -> dict[str, Any]:
        """Encode the core API's field names and nested hint/display metadata."""
        return {
            "Keyword": self.keyword,
            "Description": self.description,
            "Icon": (
                {
                    "ImageType": self.icon.image_type.value if hasattr(self.icon.image_type, "value") else self.icon.image_type,
                    "ImageData": self.icon.image_data,
                }
                if self.icon is not None
                else None
            ),
            "QueryHint": self.query_hint.to_dict() if self.query_hint else None,
            "DebounceMs": self.debounce_ms,
        }


@dataclass
class RegisterTriggerKeywordResult:
    success: bool = False


@dataclass
class UnregisterTriggerKeywordOption:
    keyword: str

    def to_dict(self) -> dict[str, str]:
        return {"Keyword": self.keyword}


@dataclass
class UnregisterTriggerKeywordResult:
    success: bool = False

"""System text-to-speech models matching Core's SpeakText/StopSpeech/ListSpeechVoices contract."""

from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Awaitable, Callable, Dict, List, Optional

from .context import Context


class SpeechEventType(str, Enum):
    STARTED = "started"
    COMPLETED = "completed"
    CANCELED = "canceled"
    FAILED = "failed"


@dataclass
class SpeechEvent:
    task_id: str = ""
    type: str = ""
    err_msg: str = ""

    @property
    def is_terminal(self) -> bool:
        return self.type in ("completed", "canceled", "failed")

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "SpeechEvent":
        return cls(
            task_id=str(data.get("TaskID", "") or ""),
            type=str(data.get("Type", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


SpeechEventCallback = Callable[[Context, SpeechEvent], Awaitable[None] | None]


@dataclass
class SpeechVoice:
    id: str = ""
    name: str = ""
    language: str = ""
    gender: str = ""
    is_default: bool = False

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "SpeechVoice":
        return cls(
            id=str(data.get("ID", "") or ""),
            name=str(data.get("Name", "") or ""),
            language=str(data.get("Language", "") or ""),
            gender=str(data.get("Gender", "") or ""),
            is_default=bool(data.get("IsDefault", False)),
        )


@dataclass
class SpeakTextOption:
    text: str
    language: str = ""
    voice: str = ""
    rate: Optional[float] = None
    pitch: Optional[float] = None
    volume: Optional[float] = None
    on_event: Optional[SpeechEventCallback] = None

    def to_dict(self) -> Dict[str, Any]:
        payload: Dict[str, Any] = {"Text": self.text}
        if self.language:
            payload["Language"] = self.language
        if self.voice:
            payload["Voice"] = self.voice
        if self.rate is not None:
            payload["Rate"] = self.rate
        if self.pitch is not None:
            payload["Pitch"] = self.pitch
        if self.volume is not None:
            payload["Volume"] = self.volume
        return payload


@dataclass
class SpeakTextResult:
    success: bool
    task_id: str = ""
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "SpeakTextResult":
        return cls(
            success=bool(data.get("Success", False)),
            task_id=str(data.get("TaskID", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class StopSpeechOption:
    task_id: str = ""

    def to_dict(self) -> Dict[str, Any]:
        return {"TaskID": self.task_id} if self.task_id else {}


@dataclass
class StopSpeechResult:
    success: bool
    stopped: bool = False
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "StopSpeechResult":
        return cls(
            success=bool(data.get("Success", False)),
            stopped=bool(data.get("Stopped", False)),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class ListSpeechVoicesOption:
    language: str = ""

    def to_dict(self) -> Dict[str, Any]:
        return {"Language": self.language} if self.language else {}


@dataclass
class ListSpeechVoicesResult:
    success: bool
    supported: bool = False
    voices: List[SpeechVoice] = field(default_factory=list)
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "ListSpeechVoicesResult":
        raw_voices = data.get("Voices") or []
        voices = [SpeechVoice.from_dict(v) for v in raw_voices if isinstance(v, dict)]
        return cls(
            success=bool(data.get("Success", False)),
            supported=bool(data.get("Supported", False)),
            voices=voices,
            err_msg=str(data.get("ErrMsg", "") or ""),
        )

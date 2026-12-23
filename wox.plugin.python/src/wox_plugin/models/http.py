"""Asynchronous streaming HTTP models matching Core's StartHttpRequest contract."""

from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Awaitable, Callable, Dict, Optional

from .context import Context


class HttpRequestState(str, Enum):
    PENDING = "pending"
    STREAMING = "streaming"
    COMPLETED = "completed"
    FAILED = "failed"
    CANCELED = "canceled"


class HttpRequestEventType(str, Enum):
    HEADERS = "headers"
    CHUNK = "chunk"
    COMPLETED = "completed"
    FAILED = "failed"
    CANCELED = "canceled"

    def is_terminal(self) -> bool:
        return self in (
            HttpRequestEventType.COMPLETED,
            HttpRequestEventType.FAILED,
            HttpRequestEventType.CANCELED,
        )


@dataclass
class HttpRequestStatus:
    id: str = ""
    state: str = ""
    status_code: int = 0
    final_url: str = ""
    bytes_received: int = 0
    content_length: int = 0
    blocked_host: str = ""
    err_code: str = ""
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "HttpRequestStatus":
        return cls(
            id=str(data.get("ID", "") or ""),
            state=str(data.get("State", "") or ""),
            status_code=int(data.get("StatusCode", 0) or 0),
            final_url=str(data.get("FinalURL", "") or ""),
            bytes_received=int(data.get("BytesReceived", 0) or 0),
            content_length=int(data.get("ContentLength", 0) or 0),
            blocked_host=str(data.get("BlockedHost", "") or ""),
            err_code=str(data.get("ErrCode", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class HttpRequestEvent:
    id: str = ""
    type: str = ""
    status_code: int = 0
    headers: Dict[str, str] = field(default_factory=dict)
    final_url: str = ""
    data: str = ""
    data_base64: str = ""
    bytes_received: int = 0
    content_length: int = 0
    blocked_host: str = ""
    err_code: str = ""
    err_msg: str = ""

    @property
    def is_terminal(self) -> bool:
        return self.type in ("completed", "failed", "canceled")

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "HttpRequestEvent":
        raw_headers = data.get("Headers") or {}
        headers = {str(k): str(v) for k, v in raw_headers.items()} if isinstance(raw_headers, dict) else {}
        return cls(
            id=str(data.get("ID", "") or ""),
            type=str(data.get("Type", "") or ""),
            status_code=int(data.get("StatusCode", 0) or 0),
            headers=headers,
            final_url=str(data.get("FinalURL", "") or ""),
            data=str(data.get("Data", "") or ""),
            data_base64=str(data.get("DataBase64", "") or ""),
            bytes_received=int(data.get("BytesReceived", 0) or 0),
            content_length=int(data.get("ContentLength", 0) or 0),
            blocked_host=str(data.get("BlockedHost", "") or ""),
            err_code=str(data.get("ErrCode", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


HttpRequestEventCallback = Callable[[Context, HttpRequestEvent], Optional[bool] | Awaitable[Optional[bool]]]


@dataclass
class StartHttpRequestOption:
    url: str
    id: str = ""
    method: str = ""
    headers: Optional[Dict[str, str]] = None
    body: str = ""
    body_base64: str = ""
    timeout_ms: int = 0
    follow_redirects: Optional[bool] = None
    max_response_bytes: int = 0
    response_binary: bool = False
    detached: bool = False
    on_event: Optional[HttpRequestEventCallback] = None

    def to_dict(self) -> Dict[str, Any]:
        payload: Dict[str, Any] = {"URL": self.url}
        if self.id:
            payload["ID"] = self.id
        if self.method:
            payload["Method"] = self.method
        if self.headers:
            payload["Headers"] = self.headers
        if self.body:
            payload["Body"] = self.body
        if self.body_base64:
            payload["BodyBase64"] = self.body_base64
        if self.timeout_ms:
            payload["TimeoutMs"] = self.timeout_ms
        if self.follow_redirects is not None:
            payload["FollowRedirects"] = self.follow_redirects
        if self.max_response_bytes:
            payload["MaxResponseBytes"] = self.max_response_bytes
        if self.response_binary:
            payload["ResponseBinary"] = True
        if self.detached:
            payload["Detached"] = True
        return payload


@dataclass
class StartHttpRequestResult:
    success: bool
    id: str = ""
    already_running: bool = False
    status: HttpRequestStatus = field(default_factory=HttpRequestStatus)
    err_code: str = ""
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "StartHttpRequestResult":
        raw_status = data.get("Status") or {}
        return cls(
            success=bool(data.get("Success", False)),
            id=str(data.get("ID", "") or ""),
            already_running=bool(data.get("AlreadyRunning", False)),
            status=HttpRequestStatus.from_dict(raw_status) if isinstance(raw_status, dict) else HttpRequestStatus(),
            err_code=str(data.get("ErrCode", "") or ""),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class CancelHttpRequestOption:
    id: str

    def to_dict(self) -> Dict[str, Any]:
        return {"ID": self.id}


@dataclass
class CancelHttpRequestResult:
    success: bool
    canceled: bool = False
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "CancelHttpRequestResult":
        return cls(
            success=bool(data.get("Success", False)),
            canceled=bool(data.get("Canceled", False)),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )


@dataclass
class GetHttpRequestStatusOption:
    id: str

    def to_dict(self) -> Dict[str, Any]:
        return {"ID": self.id}


@dataclass
class GetHttpRequestStatusResult:
    success: bool
    found: bool = False
    status: HttpRequestStatus = field(default_factory=HttpRequestStatus)
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "GetHttpRequestStatusResult":
        raw_status = data.get("Status") or {}
        return cls(
            success=bool(data.get("Success", False)),
            found=bool(data.get("Found", False)),
            status=HttpRequestStatus.from_dict(raw_status) if isinstance(raw_status, dict) else HttpRequestStatus(),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )

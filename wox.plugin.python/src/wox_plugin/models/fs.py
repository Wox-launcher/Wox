"""Filesystem read option/result models matching Core's ReadFile contract."""

from dataclasses import dataclass
from typing import Any, Dict, Optional


@dataclass
class ReadFileOption:
    path: str
    offset: int = 0
    max_bytes: Optional[int] = None
    tail_bytes: Optional[int] = None
    binary: bool = False

    def to_dict(self) -> Dict[str, Any]:
        payload: Dict[str, Any] = {"Path": self.path}
        if self.offset:
            payload["Offset"] = self.offset
        if self.max_bytes is not None:
            payload["MaxBytes"] = self.max_bytes
        if self.tail_bytes is not None:
            payload["TailBytes"] = self.tail_bytes
        if self.binary:
            payload["Binary"] = True
        return payload


@dataclass
class ReadFileResult:
    success: bool
    data: str = ""
    data_base64: str = ""
    size: int = 0
    next_offset: int = 0
    eof: bool = False
    version: str = ""
    mod_time_unix: int = 0
    mod_time_unix_milli: int = 0
    truncated: bool = False
    err_msg: str = ""

    @classmethod
    def from_dict(cls, data: Dict[str, Any]) -> "ReadFileResult":
        return cls(
            success=bool(data.get("Success", False)),
            data=str(data.get("Data", "") or ""),
            data_base64=str(data.get("DataBase64", "") or ""),
            size=int(data.get("Size", 0) or 0),
            next_offset=int(data.get("NextOffset", 0) or 0),
            eof=bool(data.get("EOF", False)),
            version=str(data.get("Version", "") or ""),
            mod_time_unix=int(data.get("ModTimeUnix", 0) or 0),
            mod_time_unix_milli=int(data.get("ModTimeUnixMilli", 0) or 0),
            truncated=bool(data.get("Truncated", False)),
            err_msg=str(data.get("ErrMsg", "") or ""),
        )

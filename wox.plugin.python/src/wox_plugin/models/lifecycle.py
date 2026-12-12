"""Task-scoped leases for external plugin processes."""

from dataclasses import dataclass


@dataclass
class AcquireKeepAliveOption:
    reason: str
    lease_id: str = ""
    key: str = ""


@dataclass
class AcquireKeepAliveResult:
    success: bool
    lease_id: str = ""
    err_msg: str = ""


@dataclass
class ReleaseKeepAliveOption:
    lease_id: str


@dataclass
class ReleaseKeepAliveResult:
    success: bool
    err_msg: str = ""

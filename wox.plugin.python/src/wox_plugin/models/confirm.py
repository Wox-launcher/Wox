"""Launcher confirmation options and response."""

from dataclasses import dataclass


@dataclass
class ConfirmOption:
    title: str
    message: str = ""
    confirm_label: str = ""
    cancel_label: str = ""
    destructive: bool = False


@dataclass
class ConfirmResult:
    confirmed: bool = False
    err_msg: str = ""

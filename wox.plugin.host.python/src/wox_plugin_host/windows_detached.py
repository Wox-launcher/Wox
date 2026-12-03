"""Preserve explicitly detached Windows subprocesses when Wox closes a plugin job."""

import functools
import inspect
import subprocess


def install_detached_launcher() -> None:
    original = subprocess.Popen.__init__
    signature = inspect.signature(original)

    @functools.wraps(original)
    def launch(*args, **kwargs):
        arguments = signature.bind(*args, **kwargs)
        flags = arguments.arguments.get("creationflags", 0)
        if flags & subprocess.DETACHED_PROCESS:
            arguments.arguments["creationflags"] = flags | subprocess.CREATE_BREAKAWAY_FROM_JOB
        return original(*arguments.args, **arguments.kwargs)

    subprocess.Popen.__init__ = launch  # type: ignore[method-assign]

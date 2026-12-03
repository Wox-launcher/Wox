"""Host-side window capabilities backed by Core RPC."""

import inspect

from wox_plugin.models.window import (
    WindowBounds,
    WindowGetBoundsResult,
    WindowSaveFileResult,
    WindowCloseResult,
    WindowContentSetResult,
    WindowContentUpdateResult,
    WindowContentCommandResult,
    WindowEvent,
    WindowEventType,
    WindowHideResult,
    WindowSetOptionsResult,
    WindowShowResult,
    window_option_payload,
)


class WindowContentProxy:
    def __init__(self, window):
        self.window = window

    async def set(self, ctx, option):
        return await self.window.call(ctx, "WindowContentSet", option, WindowContentSetResult)

    async def update(self, ctx, option):
        return await self.window.call(ctx, "WindowContentUpdate", option, WindowContentUpdateResult)

    async def command(self, ctx, option):
        return await self.window.call(ctx, "WindowContentCommand", option, WindowContentCommandResult)


class WindowProxy:
    def __init__(self, invoke, callback, on_release=None):
        self.id = ""
        self.content = WindowContentProxy(self)
        self.closed = False
        self.invoke = invoke
        self.callback = callback
        self.on_release = on_release

    def release(self):
        self.closed = True
        self.callback = None
        release, self.on_release = self.on_release, None
        # Release is local adapter cleanup; it must not dispatch plugin callbacks.
        if release is not None:
            release()

    async def event(self, ctx, payload):
        """Handle callbacks that may arrive before the creation reply."""
        if self.closed:
            return
        self.id = payload["WindowID"]
        event = WindowEvent(
            type=WindowEventType(payload["Type"]),
            window_id=self.id,
            document_id=payload.get("DocumentID", ""),
            data=payload.get("Data"),
            err_msg=payload.get("ErrMsg", ""),
        )
        if event.type == WindowEventType.CLOSED:
            self.closed = True
        if self.callback:
            result = self.callback(ctx, event)
            if inspect.isawaitable(result):
                await result

    async def call(self, ctx, method, option, result_type):
        """Keep closed proxies inert when plugin code retains a reference."""
        if self.closed:
            return result_type(success=method == "WindowClose", err_msg="" if method == "WindowClose" else "window closed")
        result = await self.invoke(ctx, method, {"windowID": self.id, "option": window_option_payload(option)})
        reply = result_type(success=result.get("Success", False), err_msg=result.get("ErrMsg", ""))
        if isinstance(reply, WindowGetBoundsResult) and result.get("Bounds"):
            for key, field in (("Bounds", "bounds"), ("RestoreBounds", "restore_bounds")):
                if b := result.get(key):
                    setattr(reply, field, WindowBounds(b["X"], b["Y"], b["Width"], b["Height"], b.get("DisplayID", "")))
        elif isinstance(reply, WindowSaveFileResult):
            reply.path = result.get("Path", "")
            reply.cancelled = result.get("Cancelled", False)
        return reply

    async def show(self, ctx, option):
        return await self.call(ctx, "WindowShow", option, WindowShowResult)

    async def hide(self, ctx, option):
        return await self.call(ctx, "WindowHide", option, WindowHideResult)

    async def close(self, ctx, option):
        return await self.call(ctx, "WindowClose", option, WindowCloseResult)

    async def get_bounds(self, ctx, option):
        return await self.call(ctx, "WindowGetBounds", option, WindowGetBoundsResult)

    async def save_file(self, ctx, option):
        return await self.call(ctx, "WindowSaveFile", option, WindowSaveFileResult)

    async def set_options(self, ctx, option):
        return await self.call(ctx, "WindowSetOptions", option, WindowSetOptionsResult)

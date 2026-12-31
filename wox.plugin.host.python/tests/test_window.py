"""Verify window operations and callbacks stay on the host RPC path."""

import asyncio
import importlib.util
import json
import sys
import unittest
from pathlib import Path
from unittest.mock import AsyncMock

package_path = Path(__file__).resolve().parents[1] / "src" / "wox_plugin_host"
spec = importlib.util.spec_from_loader("wox_plugin_host", loader=None, is_package=True)
package = importlib.util.module_from_spec(spec)
package.__path__ = [str(package_path)]
sys.modules.setdefault("wox_plugin_host", package)

from wox_plugin import (  # noqa: E402
    Context,
    CreateWindowOption,
    WindowCloseOption,
    WindowBounds,
    WindowGetBoundsOption,
    WindowSaveFileOption,
    WindowContent,
    WindowContentType,
    WindowContentSetOption,
    WindowContentUpdateOption,
    WindowContentUpdateResult,
    WindowContentCommand,
    WindowContentCommandOption,
    WindowContentCommandResult,
    WindowEventType,
    WindowThemeChangedData,
    WindowHideOption,
    WindowOptions,
    WindowPresentation,
    WindowSetOptionsOption,
    WindowShowOption,
    Button,
    create_wox_view,
)

from wox_plugin_host import jsonrpc  # noqa: E402
from wox_plugin_host.plugin_api import PluginAPI  # noqa: E402
from wox_plugin_host.plugin_manager import PluginInstance, plugin_instances  # noqa: E402


class WindowHostTest(unittest.IsolatedAsyncioTestCase):
    async def test_window_rpc_and_early_events(self):
        api = PluginAPI(AsyncMock(), "window", "Window")
        plugin_instances["window"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="window", toolbar_msg_actions={}, sys_paths=[]
        )
        self.addCleanup(lambda: plugin_instances.pop("window", None))
        calls, fired = [], []
        callback_id = ""

        async def event(payload):
            request = {"PluginId": "window", "Method": "windowEvent", "Params": {"CallbackID": callback_id, **payload}}
            await jsonrpc.handle_request_from_wox(Context.new(), request, AsyncMock())

        async def invoke(ctx, method, params):
            nonlocal callback_id
            calls.append((method, params))
            if method == "CreateWindow":
                callback_id = params["option"]["CallbackID"]
                await event({"Event": json.dumps({"Type": "ready", "WindowID": "native-1", "DocumentID": "doc-1"})})
                return {"Success": True, "WindowID": "native-1"}
            if method == "WindowGetBounds":
                return {"Success": True, "RestoreBounds": {"X": 3, "Y": 4, "Width": 200, "Height": 150}, "Bounds": {"X": -25, "Y": 10, "Width": 480, "Height": 400, "DisplayID": "left"}}
            if method == "WindowSaveFile":
                return {"Success": True, "Cancelled": True, "Path": ""}
            return {"Success": True}

        api.invoke_method = invoke
        ctx = Context.new()
        tree = '{"version":1,"root":{"type":"text","props":{"text":"hello"}}}'
        created = await api.create_window(
            ctx,
            CreateWindowOption(
                content=WindowContent(WindowContentType.WOXVIEW, tree),
                window=WindowOptions(presentation=WindowPresentation.WINDOW, topmost=False, offset_x=0, movable=True, hide_chrome=True, drag_content=True, transparent=True, pass_through_transparent=True),
                on_event=lambda ctx, e: fired.append(e),
            ),
        )
        self.assertEqual(fired[0].type, WindowEventType.READY)
        self.assertEqual(created.window.id, "native-1")
        self.assertEqual(json.loads(json.dumps(calls[0][1]))["option"]["Window"]["Presentation"], "window")
        self.assertIs(calls[0][1]["option"]["Window"]["Topmost"], False)
        self.assertEqual(calls[0][1]["option"]["Content"], {"Type": "woxview", "Data": tree})
        self.assertIs(calls[0][1]["option"]["Window"]["HideChrome"], True)
        self.assertIs(calls[0][1]["option"]["Window"]["DragContent"], True)
        self.assertIs(calls[0][1]["option"]["Window"]["Transparent"], True)
        self.assertIs(calls[0][1]["option"]["Window"]["PassThroughTransparent"], True)
        self.assertNotIn("OnEvent", calls[0][1]["option"])
        await created.window.show(ctx, WindowShowOption())
        await created.window.hide(ctx, WindowHideOption())
        geometry = await created.window.get_bounds(ctx, WindowGetBoundsOption())
        self.assertEqual(geometry.restore_bounds, WindowBounds(3, 4, 200, 150))
        frame = geometry.bounds
        self.assertEqual(frame, WindowBounds(-25, 10, 480, 400, "left"))
        await created.window.set_options(ctx, WindowSetOptionsOption(offset_y=0, topmost=False, bounds=frame))
        self.assertEqual(calls[-1][1]["option"]["Bounds"], {"X": -25, "Y": 10, "Width": 480, "Height": 400, "DisplayID": "left"})
        picker = await created.window.save_file(ctx, WindowSaveFileOption(default_file_name="Résumé.md", extension="md"))
        self.assertEqual(calls[-1][1]["option"]["DefaultFileName"], "Résumé.md")
        self.assertTrue(picker.success and picker.cancelled)
        self.assertEqual(picker.path, "")
        await created.window.content.set(ctx, WindowContentSetOption(WindowContent(WindowContentType.WOXVIEW, tree)))
        self.assertEqual(calls[-1][1]["option"]["Content"], {"Type": "woxview", "Data": tree})
        updated = await created.window.content.update(ctx, WindowContentUpdateOption(tree, "doc-1", 7))
        self.assertIsInstance(updated, WindowContentUpdateResult)
        self.assertTrue(updated.success)
        self.assertEqual(
            calls[-1], ("WindowContentUpdate", {"windowID": "native-1", "option": {"Data": tree, "DocumentID": "doc-1", "Sequence": 7}})
        )
        for command in WindowContentCommand:
            result = await created.window.content.command(ctx, WindowContentCommandOption(command, "draft/世界", "doc-1"))
            self.assertIsInstance(result, WindowContentCommandResult)
            self.assertTrue(result.success)
            wire = json.loads(json.dumps(calls[-1]))
            self.assertEqual(
                wire,
                [
                    "WindowContentCommand",
                    {"windowID": "native-1", "option": {"DocumentID": "doc-1", "Command": command.value, "Key": "draft/世界"}},
                ],
            )
        payload = {"Handler": "save", "Args": [{"name": "hello"}]}
        await event({"Event": json.dumps({"Type": "woxview_event", "WindowID": "native-1", "DocumentID": "doc-1", "Data": payload})})
        self.assertEqual(fired[-1].type, WindowEventType.WOXVIEW)
        self.assertEqual(fired[-1].data, payload)
        for dark in (False, True):
            theme: WindowThemeChangedData = {"Dark": dark}
            await event({"Event": json.dumps({"Type": "theme_changed", "WindowID": "native-1", "DocumentID": "doc-1", "Data": theme})})
            self.assertEqual(fired[-1].type, WindowEventType.THEME_CHANGED)
            self.assertEqual(fired[-1].document_id, "doc-1")
            self.assertEqual(fired[-1].data, theme)
        await event({"Release": "true"})
        self.assertFalse(api.window_callbacks)
        delivered = len(fired)
        await event({"Event": json.dumps({"Type": "theme_changed", "WindowID": "native-1", "Data": {"Dark": False}})})
        self.assertEqual(len(fired), delivered)
        count = len(calls)
        self.assertFalse((await created.window.show(ctx, WindowShowOption())).success)
        self.assertFalse((await created.window.content.update(ctx, WindowContentUpdateOption(tree))).success)
        self.assertFalse(
            (await created.window.content.command(ctx, WindowContentCommandOption(WindowContentCommand.FOCUS, "draft"))).success
        )
        self.assertTrue((await created.window.close(ctx, WindowCloseOption())).success)
        self.assertEqual(len(calls), count)

    async def test_failure_and_unload_cleanup(self):
        api = PluginAPI(AsyncMock(), "window", "Window")
        option = CreateWindowOption(WindowContent(WindowContentType.WOXVIEW, '{"version":1,"root":{"type":"text","props":{"text":""}}}'))
        api.invoke_method = AsyncMock(side_effect=RuntimeError("disconnected"))
        with self.assertRaisesRegex(RuntimeError, "disconnected"):
            await api.create_window(Context.new(), option)
        self.assertFalse(api.window_callbacks)
        api.invoke_method = AsyncMock(return_value={"Success": False, "ErrMsg": "unsupported"})
        self.assertFalse((await api.create_window(Context.new(), option)).success)
        self.assertFalse(api.window_callbacks)
        api.invoke_method = AsyncMock(return_value={"Success": True, "WindowID": "native-2"})
        created = await api.create_window(Context.new(), option)
        api.release_windows()
        self.assertFalse(api.window_callbacks)
        self.assertFalse((await created.window.hide(Context.new(), WindowHideOption())).success)

    async def test_window_binding_attaches_and_releases_once(self):
        api = PluginAPI(AsyncMock(), "window", "Window")
        events = []

        class Binding:
            def bind(self, _ctx, window):
                events.append(f"bound:{window.id}")

            def release(self):
                events.append("released")

        option = CreateWindowOption(WindowContent(WindowContentType.WOXVIEW, "{}"))
        option._wox_window_binding = Binding()
        api.invoke_method = AsyncMock(return_value={"Success": True, "WindowID": "native-3"})
        created = await api.create_window(Context.new(), option)
        self.assertTrue(created.success)
        payload = api.invoke_method.await_args.args[2]["option"]
        self.assertNotIn("_wox_window_binding", payload)
        self.assertEqual(events, ["bound:native-3"])
        api.release_windows()
        api.release_windows()
        self.assertEqual(events, ["bound:native-3", "released"])
        failed = CreateWindowOption(WindowContent(WindowContentType.WOXVIEW, "{}"))
        failed._wox_window_binding = Binding()
        api.invoke_method = AsyncMock(return_value={"Success": False, "ErrMsg": "unsupported"})
        self.assertFalse((await api.create_window(Context.new(), failed)).success)
        self.assertEqual(events, ["bound:native-3", "released", "released"])

    async def test_woxview_uses_window_rpc_and_dispatches_events(self):
        api = PluginAPI(AsyncMock(), "view", "View")
        plugin_instances["view"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="view", toolbar_msg_actions={}, sys_paths=[]
        )
        self.addCleanup(lambda: plugin_instances.pop("view", None))
        state = {"count": 0}
        calls, errors = [], []
        callback_id = ""

        async def event(payload):
            await jsonrpc.handle_request_from_wox(
                Context.new(), {"PluginId": "view", "Method": "windowEvent", "Params": {"CallbackID": callback_id, **payload}}, AsyncMock()
            )

        async def invoke(_ctx, method, params):
            nonlocal callback_id
            calls.append((method, params))
            if method == "CreateWindow":
                callback_id = params["option"]["CallbackID"]
                await event({"Event": json.dumps({"Type": "ready", "WindowID": "win", "DocumentID": "doc"})})
                return {"Success": True, "WindowID": "win"}
            return {"Success": True}

        def render(session):
            def add():
                state["count"] += 1
                session.invalidate()

            return Button(label=str(state["count"]), on_press=add)

        api.invoke_method = invoke
        option = create_wox_view(render, errors.append).as_window()
        handler = json.loads(option.content.data)["root"]["props"]["onPress"]["$handler"]
        await api.create_window(Context.new(), option)
        await event(
            {
                "Event": json.dumps(
                    {"Type": "woxview_event", "WindowID": "win", "DocumentID": "doc", "Data": {"Handler": handler, "Args": [], "Key": ""}}
                )
            }
        )
        await asyncio.sleep(0.01)
        self.assertEqual(state["count"], 1)
        update = next(params["option"] for method, params in calls if method == "WindowContentUpdate")
        self.assertEqual(json.loads(update["Data"])["root"]["props"]["label"], "1")
        self.assertEqual(update["DocumentID"], "doc")
        self.assertEqual(errors, [])
        api.release_windows()

    async def test_page_subscription_ack_and_disposal(self):
        from wox_plugin import Button, OpenSettingPageResult, RegisterSettingPageOption, create_wox_view

        api = PluginAPI(AsyncMock(), "catalog", "Catalog")
        ctx = Context.new()
        plugin_instances["catalog"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="catalog", toolbar_msg_actions={}, sys_paths=[]
        )
        self.addCleanup(lambda: plugin_instances.pop("catalog", None))
        calls, released = [], []
        updated = asyncio.Event()

        async def invoke(_ctx, method, args):
            calls.append((method, args["option"]))
            if method == "UpdateSettingPage":
                updated.set()
            return {"Success": True}

        async def send(method, **event):
            payload = json.dumps({"Key": "library", "DocumentID": "first", "Sequence": 1, **event})
            return await jsonrpc.handle_request_from_wox(
                ctx, {"PluginId": "catalog", "Method": method, "Params": {"Page": payload}}, AsyncMock()
            )

        def factory(_ctx, visit):
            view = create_wox_view(lambda s: Button(label="Apply", on_press=s.invalidate), self.fail)
            return OpenSettingPageResult(view.as_setting_page(on_mount=lambda _: lambda: released.append(visit.document_id)))

        api.invoke_method = invoke
        result = await api.register_setting_page(ctx, RegisterSettingPageOption("library", factory))
        self.assertTrue(result.success)
        opened = json.loads(await send("openSettingPage"))
        handler = json.loads(opened["Data"])["root"]["props"]["onPress"]["$handler"]
        await send("settingPageReady")
        await send("settingPageEvent", Handler=handler, Args=[])
        await asyncio.wait_for(updated.wait(), 1)
        await send("releaseSettingPage")
        await send("settingPageEvent", Handler=handler, Args=[])
        self.assertEqual(released, ["first"])
        self.assertEqual([method for method, _ in calls], ["RegisterSettingPage", "UpdateSettingPage"])
        self.assertEqual(calls[-1][1]["Sequence"], 2)

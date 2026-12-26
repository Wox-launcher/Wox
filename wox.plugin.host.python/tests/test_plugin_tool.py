"""Verify plugin tool callbacks stay on the host RPC path."""

import asyncio
import importlib.util
import json
import sys
import unittest
from pathlib import Path
from unittest.mock import AsyncMock, patch

package_path = Path(__file__).resolve().parents[1] / "src" / "wox_plugin_host"
spec = importlib.util.spec_from_loader("wox_plugin_host", loader=None, is_package=True)
package = importlib.util.module_from_spec(spec)
package.__path__ = [str(package_path)]
sys.modules.setdefault("wox_plugin_host", package)

from wox_plugin import (  # noqa: E402
    Context,
    GetPluginInfoOption,
    GetTriggerKeywordsOption,
    InvokePluginToolHandlerResult,
    PluginToolDescriptor,
    ResultActionDescriptor,
    ResultActionMatcher,
    RegisterResultActionOption,
    UnregisterResultActionOption,
    ResultPayloadType,
    RegisterPluginToolOption,
    UnregisterPluginToolOption,
    InvokePluginToolOption,
    ShowToastMsgOption,
    ToastMsgAction,
)
from wox_plugin_host import jsonrpc  # noqa: E402
from wox_plugin_host.plugin_api import PluginAPI  # noqa: E402
from wox_plugin_host.plugin_manager import PluginInstance, plugin_instances, waiting_for_response  # noqa: E402


class PluginToolHostTest(unittest.IsolatedAsyncioTestCase):
    async def test_unified_refresh(self):
        option = {"Scheduled": True, "Widgets": [{"InstanceId": "x", "Surface": "desktop", "Reason": "interval"}], "Candidates": []}
        ctx = Context.new()
        plugin = AsyncMock()
        plugin.refresh.return_value = {"Snapshots": [{"InstanceId": "x"}]}
        instance = PluginInstance(plugin=plugin, api=AsyncMock(), plugin_dir="", module_name="unified", toolbar_msg_actions={}, sys_paths=[])
        request = {"PluginId": "unified", "Method": "unifiedRefresh", "Params": {"Option": json.dumps(option)}}
        with patch.dict(plugin_instances, {"unified": instance}):
            result = await jsonrpc.handle_request_from_wox(ctx, request, AsyncMock())
            self.assertEqual(result, plugin.refresh.return_value)
            plugin.refresh.assert_awaited_once_with(ctx, option)
            plugin.refresh = None
            with self.assertRaisesRegex(ValueError, "unavailable"):
                await jsonrpc.handle_request_from_wox(ctx, request, AsyncMock())

    async def test_get_trigger_keywords_uses_core_effective_triggers(self):
        api = PluginAPI(AsyncMock(), "owner", "Owner")
        ctx = Context.new()
        api.invoke_method = AsyncMock(return_value={"TriggerKeywords": ["*", "custom", "runtime"]})
        result = await api.get_trigger_keywords(ctx, GetTriggerKeywordsOption())
        self.assertEqual(result.trigger_keywords, ["*", "custom", "runtime"])
        api.invoke_method.assert_awaited_once_with(ctx, "GetTriggerKeywords", {"option": "{}"})

    async def test_get_plugin_info_parses_the_target_snapshot(self):
        api = PluginAPI(AsyncMock(), "owner", "Owner")
        ctx = Context.new()
        api.invoke_method = AsyncMock(
            return_value={
                "PluginId": "target",
                "Installed": True,
                "Enabled": True,
                "Ready": False,
                "Version": "1.0.0",
                "Icon": {"ImageType": "absolute", "ImageData": "/plugin/icon.png"},
                "TriggerKeywords": ["target"],
            }
        )
        result = await api.get_plugin_info(ctx, GetPluginInfoOption(plugin_id="target"))
        api.invoke_method.assert_awaited_once_with(ctx, "GetPluginInfo", {"option": '{"PluginId": "target"}'})
        self.assertTrue(result.installed and result.enabled)
        self.assertFalse(result.ready)
        self.assertEqual(result.version, "1.0.0")
        self.assertEqual(result.trigger_keywords, ["target"])
        self.assertEqual(result.icon.image_data, "/plugin/icon.png")

    async def test_toast_callback_is_one_shot_and_can_be_released(self):
        api = PluginAPI(AsyncMock(), "toast", "Toast")
        plugin_instances["toast"] = PluginInstance(plugin=object(), api=api, plugin_dir="", module_name="toast", toolbar_msg_actions={}, sys_paths=[])
        api.invoke_method = AsyncMock(return_value={"Success": True, "ErrMsg": ""})
        fired = []
        option = ShowToastMsgOption(message="done", action=ToastMsgAction(name="Open", action=lambda ctx, data: fired.append(data.context_data)))
        await api.show_toast_msg(Context.new(), option)
        callback_id = next(iter(api.toast_callbacks))
        request = {"PluginId": "toast", "PluginName": "Toast", "Method": "toastMsgAction", "Params": {"CallbackId": callback_id, "Invoke": "true", "ContextData": '{"path":"test"}'}}
        await jsonrpc.handle_request_from_wox(Context.new(), request, AsyncMock())
        await jsonrpc.handle_request_from_wox(Context.new(), request, AsyncMock())
        self.assertEqual(fired, [{"path": "test"}])
        await api.show_toast_msg(Context.new(), option)
        request["Params"]["CallbackId"] = next(iter(api.toast_callbacks))
        request["Params"]["Invoke"] = "false"
        await jsonrpc.handle_request_from_wox(Context.new(), request, AsyncMock())
        self.assertEqual(len(fired), 1)
        self.assertFalse(api.toast_callbacks)
        del plugin_instances["toast"]

    async def test_unload_waits_for_handler_and_rejects_new_calls(self):
        api = PluginAPI(AsyncMock(), "notes", "Notes")
        plugin_instances["notes"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="notes", toolbar_msg_actions={}, sys_paths=[]
        )
        started, release = asyncio.Event(), asyncio.Event()

        async def handler(ctx, option):
            started.set()
            await release.wait()
            return InvokePluginToolHandlerResult(output={})

        api.plugin_tool_callbacks["cb"] = handler
        request = {"PluginId": "notes", "Params": {"CallbackId": "cb", "Arguments": "{}"}}
        invocation = asyncio.create_task(jsonrpc.on_invoke_plugin_tool(Context.new(), request))
        await started.wait()
        stopping = asyncio.create_task(api.stop_plugin_tools())
        await asyncio.sleep(0)
        self.assertFalse(stopping.done())
        rejected = await jsonrpc.on_invoke_plugin_tool(Context.new(), request)
        self.assertEqual(rejected["Error"]["Code"], "PLUGIN_UNAVAILABLE")
        release.set()
        await asyncio.wait_for(asyncio.gather(invocation, stopping), timeout=1)
        self.assertFalse(api.plugin_tool_calls)

    async def test_execute_and_submit_deliver_only_registered_subject(self):
        api = PluginAPI(AsyncMock(), "action-owner", "Owner")
        plugin_instances["action-owner"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="owner", toolbar_msg_actions={}, sys_paths=[]
        )
        self.addCleanup(plugin_instances.pop, "action-owner", None)
        ctx = Context.new()
        api.invoke_method = AsyncMock(return_value={"Success": True})
        action = ResultActionDescriptor("save", "Save", ResultActionMatcher(types=[ResultPayloadType.TEXT]))
        seen = []
        for kind, method in [("execute", "onExecuteResultAction"), ("form", "onSubmitResultActionForm")]:
            action.type = kind
            option = RegisterResultActionOption(action, handler=lambda _, s: seen.append(s), on_submit=lambda _, s: seen.append(s))
            self.assertTrue((await api.register_result_action(ctx, option)).success)
            wire = json.loads(api.invoke_method.await_args.args[2]["option"])
            self.assertEqual(set(wire), {"Action", "CallbackId"})
            self.assertEqual(len(api.registered_result_actions), 1)
            subject = {"Source": {"PluginId": "producer", "Title": "Row"}, "Payload": {"Type": "text", "Text": "selected"}}
            if kind == "form":
                subject["Values"] = {"title": "edited"}
            request = {
                "PluginId": "action-owner",
                "Method": method,
                "Params": {"CallbackId": wire["CallbackId"], "ActionContext": json.dumps(subject)},
            }
            await jsonrpc.handle_request_from_wox(ctx, request, AsyncMock())
        self.assertEqual([s.payload.text for s in seen], ["selected", "selected"])
        self.assertEqual(seen[1].values, {"title": "edited"})
        self.assertEqual(seen[0].source.plugin_id, "producer")
        await api.unregister_result_action(ctx, UnregisterResultActionOption("save"))
        self.assertFalse(api.registered_result_actions)
        with self.assertRaises(ValueError):
            await jsonrpc.handle_request_from_wox(ctx, request, AsyncMock())
        with self.assertRaises(ValueError):
            await jsonrpc.handle_request_from_wox(ctx, {"PluginId": "action-owner", "Method": "onExecuteResultAction", "Params": {}}, AsyncMock())

    async def test_duplicate_failure_preserves_original_callback_until_unregister(self):
        api = PluginAPI(AsyncMock(), "notes", "Notes")
        api.invoke_method = AsyncMock(
            side_effect=[
                {"Error": None},
                {"Error": {"Code": "TOOL_ALREADY_REGISTERED", "Message": "duplicate"}},
                {"Error": {"Code": "EXECUTION_FAILED", "Message": "unregister failed"}},
                {"Error": None},
            ]
        )
        option = RegisterPluginToolOption(
            tool=PluginToolDescriptor(name="ping", description="Ping", input_schema={"type": "object"}, output_schema={"type": "object"}),
            handler=lambda ctx, option: InvokePluginToolHandlerResult(output={}),
        )
        await api.register_plugin_tool(Context.new(), option)
        original = api.plugin_tool_callback_ids["ping"]
        await api.register_plugin_tool(Context.new(), option)
        self.assertEqual(api.plugin_tool_callback_ids["ping"], original)
        self.assertEqual(len(api.plugin_tool_callbacks), 1)
        await api.unregister_plugin_tool(Context.new(), UnregisterPluginToolOption(name="ping"))
        self.assertIn(original, api.plugin_tool_callbacks)
        await api.unregister_plugin_tool(Context.new(), UnregisterPluginToolOption(name="ping"))
        self.assertFalse(api.plugin_tool_callbacks)
        self.assertFalse(api.plugin_tool_callback_ids)

    async def test_nested_invoke_forwards_parent_token(self):
        api = PluginAPI(AsyncMock(), "notes", "Notes")
        api.invoke_method = AsyncMock(return_value={"Output": {}, "Error": None})
        plugin_instances["notes"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="notes", toolbar_msg_actions={}, sys_paths=[]
        )

        async def handler(ctx, option):
            await api.invoke_plugin_tool(ctx, InvokePluginToolOption(plugin_id="other", name="ping"))
            return InvokePluginToolHandlerResult(output={})

        api.plugin_tool_callbacks["cb"] = handler
        await jsonrpc.on_invoke_plugin_tool(
            Context.new(),
            {
                "PluginId": "notes",
                "Params": {"CallbackId": "cb", "Arguments": "{}", "PluginToolCallId": "parent-token"},
            },
        )
        self.assertEqual(api.invoke_method.call_args.args[2]["PluginToolCallId"], "parent-token")

    async def asyncTearDown(self):
        plugin_instances.clear()
        waiting_for_response.clear()

    async def test_register_and_invoke_round_trip(self):
        sent = []

        async def send(raw):
            request = json.loads(raw)
            sent.append(request)
            asyncio.get_running_loop().call_soon(lambda: waiting_for_response.pop(request["Id"]).set_result({"Error": None}))

        ws = AsyncMock()
        ws.send.side_effect = send
        api = PluginAPI(ws, "notes", "Notes")
        plugin_instances["notes"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="notes", toolbar_msg_actions={}, sys_paths=[]
        )

        async def handler(ctx, option):
            return InvokePluginToolHandlerResult(output={"noteId": option.arguments["text"]})

        with (
            patch("wox_plugin_host.plugin_manager.current_connection", ws),
            patch.object(jsonrpc.logger, "info", new=AsyncMock()),
            patch.object(jsonrpc.logger, "error", new=AsyncMock()),
        ):
            result = await api.register_plugin_tool(
                Context.new(),
                RegisterPluginToolOption(
                    tool=PluginToolDescriptor(
                        name="echo_text", description="Echo", input_schema={"type": "object"}, output_schema={"type": "object"}
                    ),
                    handler=handler,
                ),
            )
            self.assertIsNone(result.error)
            callback_id = api.plugin_tool_callback_ids["echo_text"]
            invoked = await jsonrpc.handle_request_from_wox(
                Context.new(),
                {
                    "Method": "onInvokePluginTool",
                    "PluginId": "notes",
                    "PluginName": "Notes",
                    "Params": {"CallbackId": callback_id, "Arguments": json.dumps({"text": "hello"})},
                },
                ws,
            )
        self.assertEqual(invoked["Output"]["noteId"], "hello")
        self.assertIsNone(invoked["Error"])
        self.assertEqual(sent[0]["Method"], "RegisterPluginTool")

    async def test_handler_exception_becomes_execution_failed(self):
        api = PluginAPI(AsyncMock(), "notes", "Notes")
        plugin_instances["notes"] = PluginInstance(
            plugin=object(), api=api, plugin_dir="", module_name="notes", toolbar_msg_actions={}, sys_paths=[]
        )

        def handler(_ctx, _option):
            raise RuntimeError("boom")

        api.plugin_tool_callbacks["cb"] = handler
        with patch.object(jsonrpc.logger, "info", new=AsyncMock()), patch.object(jsonrpc.logger, "error", new=AsyncMock()):
            invoked = await jsonrpc.handle_request_from_wox(
                Context.new(),
                {
                    "Method": "onInvokePluginTool",
                    "PluginId": "notes",
                    "PluginName": "Notes",
                    "Params": {"CallbackId": "cb", "Arguments": "{}"},
                },
                AsyncMock(),
            )
        self.assertEqual(invoked["Error"]["Code"], "EXECUTION_FAILED")


if __name__ == "__main__":
    unittest.main()

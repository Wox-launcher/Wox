from wox_plugin.woxview import (
    RegisterSettingPageOption,
    RegisterSettingPageResult,
    UnregisterSettingPageOption,
    UnregisterSettingPageResult,
    OpenSettingPageOption,
    SettingPage,
)
from wox_plugin.models.hotkey import HotkeyEvent, OnHotkeyOption, OnHotkeyResult
import inspect
from .plugin_window import WindowProxy
from wox_plugin.models.window import CreateWindowOption, CreateWindowResult, window_option_payload
from .result_actions import ResultActions
from copy import copy
import asyncio
import json
import uuid
from typing import Any, Awaitable, Callable, Dict, Optional

from .ipc import HostConnection
from wox_plugin import (
    AIModel,
    ChatOptions,
    MarkAttentionReadOption,
    MarkAttentionReadResult,
    PushAttentionRequest,
    ChangeQueryParam,
    ChatStreamCallback,
    Context,
    Conversation,
    LogLevel,
    MetadataCommand,
    MRUData,
    PluginSettingDefinitionItem,
    PublicAPI,
    RemoveResultOption,
    RemoveResultResult,
    UpdatePluginPreviewOption,
    UpdatePluginPreviewResult,
    UpdatePluginPreviewDataOption,
    UpdatePluginPreviewDataResult,
    Query,
    RefreshQueryParam,
    Result,
    ResultActionType,
    PasteOption,
    PasteResult,
    ScreenshotOption,
    ScreenshotResult,
    GetThemeColorsOption,
    GetThemeColorsResult,
    OSPermissionOption,
    OSPermissionResult,
    AcquireKeepAliveOption,
    AcquireKeepAliveResult,
    ReleaseKeepAliveOption,
    ReleaseKeepAliveResult,
    RegisterTriggerKeywordOption,
    RegisterTriggerKeywordResult,
    GetTriggerKeywordsOption,
    GetTriggerKeywordsResult,
    GetPluginInfoOption,
    GetPluginInfoResult,
    DragOutEvent,
    DragOutListenOption,
    DragOutListenResult,
    UnregisterTriggerKeywordOption,
    UnregisterTriggerKeywordResult,
    InvokePluginToolOption,
    InvokePluginToolResult,
    ListPluginToolsOption,
    ListPluginToolsResult,
    PluginToolHandler,
    RegisterResultActionOption,
    RegisterResultActionResult,
    UnregisterResultActionOption,
    UnregisterResultActionResult,
    QueryResultPayload,
    RegisterPluginToolOption,
    RegisterPluginToolResult,
    UnregisterPluginToolOption,
    UnregisterPluginToolResult,
    ListSettingsOption,
    ListSettingsResult,
    SetSettingsOption,
    SetSettingsResult,
    MatchStringsOption,
    MatchStringsResult,
    StringMatch,
    GetDataFolderOption,
    GetDataFolderResult,
    ReadDataFileOption,
    ReadDataFileResult,
    WriteDataFileOption,
    WriteDataFileResult,
    DeleteDataFileOption,
    DeleteDataFileResult,
    DataFileEntry,
    ListDataFilesOption,
    ListDataFilesResult,
    CopyFileToDataOption,
    CopyFileToDataResult,
    EnsureDataFileOption,
    EnsureDataFileResult,
    SyncDataFileOption,
    SyncDataFileResult,
    OpenDataFileOption,
    OpenDataFileResult,
    StoredPluginSetting,
    SetSettingOption,
    SetSettingResult,
    ConfirmOption,
    ConfirmResult,
    ShowToastMsgOption,
    ShowToastMsgResult,
    ToastMsgActionContext,
    ToolbarMsg,
    UpdatableResult,
    WoxImage,
    ReadFileOption,
    ReadFileResult,
    StartHttpRequestOption,
    StartHttpRequestResult,
    CancelHttpRequestOption,
    CancelHttpRequestResult,
    GetHttpRequestStatusOption,
    GetHttpRequestStatusResult,
    HttpRequestEventCallback,
    GetClipboardRevisionOption,
    GetClipboardRevisionResult,
    CopyIfUnchangedOption,
    CopyIfUnchangedResult,
    SpeakTextOption,
    SpeakTextResult,
    StopSpeechOption,
    StopSpeechResult,
    ListSpeechVoicesOption,
    ListSpeechVoicesResult,
    SpeechEventCallback,
)

from . import logger
from .constants import PLUGIN_JSONRPC_TYPE_REQUEST
from . import plugin_manager
from .plugin_manager import waiting_for_response


class PluginAPI(PublicAPI):
    def __init__(self, ws: HostConnection, plugin_id: str, plugin_name: str, result_actions: ResultActions | None = None):
        self.result_actions = result_actions if result_actions is not None else ResultActions()
        self.plugin_id = plugin_id
        self.plugin_name = plugin_name
        self.setting_change_callbacks: Dict[str, Callable[[Context, str, str], Awaitable[None] | None]] = {}
        self.page_factories: dict[str, RegisterSettingPageOption] = {}
        self.pages: dict[str, SettingPage | None] = {}
        self.get_dynamic_setting_callbacks: Dict[
            str, Callable[[Context, str], PluginSettingDefinitionItem | Awaitable[PluginSettingDefinitionItem]]
        ] = {}
        self.deep_link_callbacks: Dict[str, Callable[[Context, Dict[str, str]], Awaitable[None] | None]] = {}
        self.unload_callbacks: Dict[str, Callable[[Context], Awaitable[None] | None]] = {}
        self.enter_plugin_query_callbacks: Dict[str, Callable[[Context], Awaitable[None] | None]] = {}
        self.leave_plugin_query_callbacks: Dict[str, Callable[[Context], Awaitable[None] | None]] = {}
        self.drag_out_callbacks: Dict[str, Callable[[Context, DragOutEvent], Awaitable[None] | None]] = {}
        self.llm_stream_callbacks: Dict[str, ChatStreamCallback] = {}
        self.mru_restore_callbacks: Dict[str, Callable[[Context, MRUData], Optional[Result] | Awaitable[Optional[Result]]]] = {}
        self.registered_result_actions: dict[str, RegisterResultActionOption] = {}
        self.result_action_ids: dict[str, str] = {}
        self.result_action_mutation = asyncio.Lock()
        self.plugin_tool_callbacks: Dict[str, PluginToolHandler] = {}
        self.plugin_tool_callback_ids: Dict[str, str] = {}
        self.plugin_tool_calls: set[asyncio.Task[Any]] = set()
        self.plugin_tools_stopping = False
        self.hotkey_callbacks: dict[str, Callable[[Context, HotkeyEvent], Awaitable[None] | None]] = {}
        self.hotkey_tasks: set[asyncio.Task[Any]] = set()
        self.window_callbacks: dict[str, WindowProxy] = {}
        self.toast_callbacks: Dict[str, Callable[[Context, ToastMsgActionContext], Awaitable[None] | None]] = {}
        self.http_request_callbacks: Dict[str, HttpRequestEventCallback] = {}
        self.speech_callbacks: Dict[str, SpeechEventCallback] = {}

    async def invoke_method(self, ctx: Context, method: str, params: Dict[str, Any]) -> Any:
        """Invoke a method on Wox"""
        request_id = str(uuid.uuid4())
        trace_id = ctx.get_trace_id()

        if method != "Log":
            await logger.info(
                trace_id,
                f"start invoke method to Wox: {method}, id: {request_id}",
            )

        # Core expects all params as strings; serialize non-string values to JSON strings.
        serialized_params: Dict[str, str] = {}
        for key, value in params.items():
            if value is None:
                continue
            if isinstance(value, str):
                serialized_params[key] = value
            else:
                serialized_params[key] = json.dumps(value)

        request = {
            "TraceId": trace_id,
            "SessionId": ctx.values.get("SessionId", ""),
            "QueryId": ctx.values.get("QueryId", ""),
            "Id": request_id,
            "Method": method,
            "Type": PLUGIN_JSONRPC_TYPE_REQUEST,
            "Params": serialized_params,
            "PluginId": self.plugin_id,
            "PluginName": self.plugin_name,
        }

        ws = plugin_manager.current_connection
        if ws is None:
            raise RuntimeError("host IPC is not connected")

        # Register before send so a response that arrives immediately is not missed.
        future: asyncio.Future[Any] = asyncio.Future()
        waiting_for_response[request_id] = future
        try:
            await ws.send(json.dumps(request))
            return await future
        except Exception as e:
            waiting_for_response.pop(request_id, None)
            if not future.done():
                future.cancel()
            await logger.error(trace_id, f"invoke method failed: {type(e).__name__}")
            raise e

    async def change_query(self, ctx: Context, query: ChangeQueryParam) -> None:
        """Change the query in Wox"""
        params = {
            "queryType": query.query_type,
            "queryHint": json.dumps(query.query_hint.to_dict() if query.query_hint else None),
            "queryText": query.query_text,
            "querySelection": (query.query_selection.__dict__ if query.query_selection else None),
            "queryContextData": json.dumps(query.context_data or {}),
        }
        await self.invoke_method(ctx, "ChangeQuery", params)

    async def hide_app(self, ctx: Context) -> None:
        """Hide the Wox window"""
        await self.invoke_method(ctx, "HideApp", {})

    async def show_app(self, ctx: Context) -> None:
        """Show the Wox window"""
        await self.invoke_method(ctx, "ShowApp", {})

    async def is_visible(self, ctx: Context) -> bool:
        """Check if Wox window is currently visible"""
        result = await self.invoke_method(ctx, "IsVisible", {})
        return bool(result) if result is not None else False

    async def notify(self, ctx: Context, message: str) -> None:
        """Show a notification message"""
        await self.invoke_method(ctx, "Notify", {"message": message})

    async def on_hotkey(self, ctx: Context, option: OnHotkeyOption) -> OnHotkeyResult:
        """Install callback ownership before Core can emit an event."""
        if not callable(option.callback):
            return OnHotkeyResult(err_msg="hotkey callback is required")
        callback_id = str(uuid.uuid4())
        self.hotkey_callbacks[callback_id] = option.callback
        try:
            result = await self.invoke_method(ctx, "OnHotkey", {"option": json.dumps({"CallbackID": callback_id})})
            if not result.get("Success"):
                self.hotkey_callbacks.pop(callback_id, None)
            return OnHotkeyResult(success=result.get("Success", False), err_msg=result.get("ErrMsg", ""))
        except BaseException:
            self.hotkey_callbacks.pop(callback_id, None)
            raise

    def dispatch_hotkey(self, ctx: Context, callback_id: str, data: dict) -> asyncio.Task | None:
        """Acknowledge dispatch immediately so a pending start cannot block release."""
        callback = self.hotkey_callbacks.get(callback_id)
        if not callback:
            return None
        event = HotkeyEvent.from_dict(data)

        async def run():
            try:
                result = callback(ctx, event)
                if inspect.isawaitable(result):
                    await result
            except asyncio.CancelledError:
                pass
            except Exception as error:
                await logger.error(ctx.get_trace_id(), f"hotkey callback failed: {type(error).__name__}")

        task = asyncio.create_task(run())
        self.hotkey_tasks.add(task)
        task.add_done_callback(self.hotkey_tasks.discard)
        return task

    def release_hotkeys(self):
        """Stop delivery and cancel tasks owned by this init cycle."""
        self.hotkey_callbacks.clear()
        for task in self.hotkey_tasks:
            task.cancel()
        self.hotkey_tasks.clear()

    def release_windows(self):
        for window in self.window_callbacks.values():
            window.release()
        self.window_callbacks.clear()

    async def create_window(self, ctx: Context, option: CreateWindowOption) -> CreateWindowResult:
        """Register events before Core can finish loading the native document."""
        callback_id = str(uuid.uuid4())
        binding = getattr(option, "_wox_window_binding", None)
        window = WindowProxy(self.invoke_method, option.on_event, binding.release if binding is not None else None)
        self.window_callbacks[callback_id] = window
        try:
            payload = window_option_payload(option)
            payload["CallbackID"] = callback_id
            result = await self.invoke_method(ctx, "CreateWindow", {"option": payload})
            if not result.get("Success", False):
                window.release()
                self.window_callbacks.pop(callback_id, None)
                return CreateWindowResult(err_msg=result.get("ErrMsg", ""))
            window.id = result["WindowID"]
            if binding is not None:
                binding.bind(ctx, window)
            return CreateWindowResult(success=True, window=window, window_id=window.id)
        except BaseException:
            window.release()
            self.window_callbacks.pop(callback_id, None)
            raise

    async def confirm(self, ctx: Context, option: ConfirmOption) -> ConfirmResult:
        """Wait for an explicit decision in the calling launcher."""
        payload = {
            "Title": option.title,
            "Message": option.message,
            "ConfirmLabel": option.confirm_label,
            "CancelLabel": option.cancel_label,
            "Destructive": option.destructive,
        }
        result = await self.invoke_method(ctx, "Confirm", {"option": payload})
        return ConfirmResult(confirmed=result.get("Confirmed") is True, err_msg=result.get("ErrMsg", ""))

    async def show_toast_msg(self, ctx: Context, option: ShowToastMsgOption) -> ShowToastMsgResult:
        """Register a one-shot action and show a transient notification."""
        if option.action and not callable(option.action.action):
            return ShowToastMsgResult(err_msg="action callback is required")
        callback_id = str(uuid.uuid4()) if option.action else ""
        action = None
        if option.action:
            self.toast_callbacks[callback_id] = option.action.action
            action = {"Name": option.action.name, "ContextData": option.action.context_data, "CallbackId": callback_id}
        try:
            result = await self.invoke_method(
                ctx, "ShowToastMsg", {"option": {"Message": option.message, "Title": option.title, "Action": action}}
            )
            parsed = ShowToastMsgResult(success=result.get("Success", False), err_msg=result.get("ErrMsg", ""))
            if not parsed.success:
                self.toast_callbacks.pop(callback_id, None)
            return parsed
        except Exception:
            self.toast_callbacks.pop(callback_id, None)
            raise

    async def push_attention(self, ctx: Context, request: PushAttentionRequest) -> None:
        """Push a persistent attention item into Wox."""
        await self.invoke_method(ctx, "PushAttention", {"request": request.to_json()})

    async def mark_attention_read(self, ctx: Context, option: MarkAttentionReadOption) -> MarkAttentionReadResult:
        """Sync a read from the source service."""
        result = await self.invoke_method(ctx, "MarkAttentionRead", {"option": option.to_json()})
        return MarkAttentionReadResult(success=result.get("success", False))

    async def show_toolbar_msg(self, ctx: Context, msg: ToolbarMsg) -> None:
        from .plugin_manager import plugin_instances

        plugin_instance = plugin_instances.get(self.plugin_id)
        snapshot_id = ""
        wire_msg = json.loads(msg.to_json())
        if plugin_instance:
            callbacks = {}
            for action, wire_action in zip(msg.actions, wire_msg["Actions"]):
                action_id = action.id or str(uuid.uuid4())
                action.id = action_id
                wire_action["Id"] = action_id
                callback = action.action
                if callable(callback):
                    callbacks[action_id] = callback
            if msg.actions:
                snapshot_id = str(uuid.uuid4())
                plugin_instance.toolbar_msg_actions[snapshot_id] = callbacks
                wire_msg["HostSnapshotId"] = snapshot_id

        try:
            await self.invoke_method(ctx, "ShowToolbarMsg", {"msg": wire_msg, "managedToolbar": "true"})
        except Exception:
            if plugin_instance and snapshot_id:
                plugin_instance.toolbar_msg_actions.pop(snapshot_id, None)
            raise

    async def clear_toolbar_msg(self, ctx: Context, toolbar_msg_id: str) -> None:
        await self.invoke_method(ctx, "ClearToolbarMsg", {"toolbarMsgId": toolbar_msg_id})

    async def log(self, ctx: Context, level: LogLevel, msg: str) -> None:
        """Write log"""
        await self.invoke_method(ctx, "Log", {"level": level, "msg": msg})

    async def get_translation(self, ctx: Context, key: str) -> str:
        """Get a translation for a key"""
        result = await self.invoke_method(ctx, "GetTranslation", {"key": key})
        return str(result) if result is not None else key

    async def get_setting(self, ctx: Context, key: str) -> str:
        """Get a setting value"""
        result = await self.invoke_method(ctx, "GetSetting", {"key": key})
        return str(result) if result is not None else ""

    async def save_setting(self, ctx: Context, key: str, value: str, is_platform_specific: bool) -> None:
        """Save a setting value"""
        await self.invoke_method(
            ctx,
            "SaveSetting",
            {"key": key, "value": value, "isPlatformSpecific": is_platform_specific},
        )

    async def list_settings(self, ctx: Context, option: ListSettingsOption) -> ListSettingsResult:
        payload = {"Prefix": option.prefix, "Cursor": option.cursor, "Limit": option.limit}
        result = await self.invoke_method(ctx, "ListSettings", {"option": json.dumps(payload)})
        return ListSettingsResult(
            success=result["Success"],
            items=[StoredPluginSetting(row["Key"], row["Value"], row["IsLocal"]) for row in result.get("Items") or []],
            next_cursor=result["NextCursor"],
            errmsg=result["ErrMsg"],
        )

    async def set_settings(self, ctx: Context, option: SetSettingsOption) -> SetSettingsResult:
        payload = {"Items": [edit.to_dict() for edit in option.items]}
        result = await self.invoke_method(ctx, "SetSettings", {"option": json.dumps(payload)})
        return SetSettingsResult(success=result["Success"], conflict_key=result["ConflictKey"], errmsg=result["ErrMsg"])

    async def match_strings(self, ctx: Context, option: MatchStringsOption) -> MatchStringsResult:
        result = await self.invoke_method(
            ctx, "MatchStrings", {"option": json.dumps({"Query": option.query, "Candidates": option.candidates})}
        )
        return MatchStringsResult(matches=[StringMatch(m["Matched"], m["Score"]) for m in result["Matches"]])

    async def get_data_folder(self, ctx: Context, option: GetDataFolderOption) -> GetDataFolderResult:
        result = await self.invoke_method(ctx, "GetDataFolder", {"option": "{}"})
        return GetDataFolderResult(success=result["Success"], path=result["Path"], errmsg=result["ErrMsg"])

    async def read_data_file(self, ctx: Context, option: ReadDataFileOption) -> ReadDataFileResult:
        result = await self.invoke_method(ctx, "ReadDataFile", {"option": json.dumps({"Path": option.path, "Binary": option.binary})})
        return ReadDataFileResult(
            success=bool(result.get("Success", False)),
            found=bool(result.get("Found", False)),
            data=str(result.get("Data", "") or ""),
            data_base64=str(result.get("DataBase64", "") or ""),
            path=str(result.get("Path", "") or ""),
            size=int(result.get("Size", 0) or 0),
            sync_status=str(result.get("SyncStatus", "") or ""),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def write_data_file(self, ctx: Context, option: WriteDataFileOption) -> WriteDataFileResult:
        result = await self.invoke_method(
            ctx,
            "WriteDataFile",
            {
                "option": json.dumps(
                    {
                        "Path": option.path,
                        "Data": option.data,
                        "DataBase64": option.data_base64,
                        "Sync": option.sync,
                    }
                )
            },
        )
        return WriteDataFileResult(
            success=bool(result.get("Success", False)),
            path=str(result.get("Path", "") or ""),
            size=int(result.get("Size", 0) or 0),
            sync_status=str(result.get("SyncStatus", "") or ""),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def delete_data_file(self, ctx: Context, option: DeleteDataFileOption) -> DeleteDataFileResult:
        result = await self.invoke_method(ctx, "DeleteDataFile", {"option": json.dumps({"Path": option.path})})
        return DeleteDataFileResult(
            success=bool(result.get("Success", False)),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def list_data_files(self, ctx: Context, option: ListDataFilesOption) -> ListDataFilesResult:
        result = await self.invoke_method(ctx, "ListDataFiles", {"option": json.dumps({"Prefix": option.prefix})})
        files = [
            DataFileEntry(
                path=str(item.get("Path", "") or ""),
                size=int(item.get("Size", 0) or 0),
                mod_time_unix=int(item.get("ModTimeUnix", 0) or 0),
                sync_status=str(item.get("SyncStatus", "") or ""),
            )
            for item in (result.get("Files") or [])
        ]
        return ListDataFilesResult(
            success=bool(result.get("Success", False)),
            root_path=str(result.get("RootPath", "") or ""),
            files=files,
            truncated=bool(result.get("Truncated", False)),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def copy_file_to_data(self, ctx: Context, option: CopyFileToDataOption) -> CopyFileToDataResult:
        result = await self.invoke_method(
            ctx,
            "CopyFileToData",
            {
                "option": json.dumps(
                    {
                        "SourcePath": option.source_path,
                        "DestPath": option.dest_path,
                        "Sync": option.sync,
                    }
                )
            },
        )
        return CopyFileToDataResult(
            success=bool(result.get("Success", False)),
            path=str(result.get("Path", "") or ""),
            size=int(result.get("Size", 0) or 0),
            sync_status=str(result.get("SyncStatus", "") or ""),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def ensure_data_file(self, ctx: Context, option: EnsureDataFileOption) -> EnsureDataFileResult:
        result = await self.invoke_method(ctx, "EnsureDataFile", {"option": json.dumps({"Path": option.path})})
        return EnsureDataFileResult(
            success=bool(result.get("Success", False)),
            found=bool(result.get("Found", False)),
            path=str(result.get("Path", "") or ""),
            size=int(result.get("Size", 0) or 0),
            sync_status=str(result.get("SyncStatus", "") or ""),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def sync_data_file(self, ctx: Context, option: SyncDataFileOption) -> SyncDataFileResult:
        result = await self.invoke_method(ctx, "SyncDataFile", {"option": json.dumps({"Path": option.path})})
        return SyncDataFileResult(
            success=bool(result.get("Success", False)),
            path=str(result.get("Path", "") or ""),
            size=int(result.get("Size", 0) or 0),
            sync_status=str(result.get("SyncStatus", "") or ""),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def open_data_file(self, ctx: Context, option: OpenDataFileOption) -> OpenDataFileResult:
        result = await self.invoke_method(
            ctx,
            "OpenDataFile",
            {"option": json.dumps({"Path": option.path, "Reveal": bool(option.reveal)})},
        )
        return OpenDataFileResult(
            success=bool(result.get("Success", False)),
            revealed=bool(result.get("Revealed", False)),
            errmsg=str(result.get("ErrMsg", "") or ""),
        )

    async def set_setting(self, ctx: Context, option: SetSettingOption) -> SetSettingResult:
        """Save a setting value with explicit persistence options."""
        response = await self.invoke_method(ctx, "SetSetting", {"option": json.dumps(option.to_dict())})
        if not isinstance(response, dict):
            return SetSettingResult(success=False, errmsg="invalid SetSetting response")

        return SetSettingResult(
            success=bool(response.get("Success", False)),
            errmsg=str(response.get("ErrMsg", "") or ""),
        )

    async def on_setting_changed(
        self,
        ctx: Context,
        callback: Callable[[Context, str, str], Awaitable[None] | None],
    ) -> None:
        """Register setting changed callback"""
        callback_id = str(uuid.uuid4())
        self.setting_change_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnPluginSettingChanged", {"callbackId": callback_id})

    async def register_setting_page(self, ctx: Context, option: RegisterSettingPageOption) -> RegisterSettingPageResult:
        """Register the factory before Core can request the first document."""
        if option.key in self.page_factories:
            return RegisterSettingPageResult(False, "Duplicate setting page")
        self.page_factories[option.key] = option
        try:
            result = await self.invoke_method(ctx, "RegisterSettingPage", {"option": {"Key": option.key}})
            if not result["Success"]:
                self.page_factories.pop(option.key, None)
            return RegisterSettingPageResult(result["Success"], result.get("ErrMsg", ""))
        except BaseException:
            self.page_factories.pop(option.key, None)
            raise

    async def unregister_setting_page(self, ctx: Context, option: UnregisterSettingPageOption) -> UnregisterSettingPageResult:
        result = await self.invoke_method(ctx, "UnregisterSettingPage", {"option": {"Key": option.key}})
        if result["Success"]:
            self.page_factories.pop(option.key, None)
        return UnregisterSettingPageResult(result["Success"], result.get("ErrMsg", ""))

    async def setting_page_message(self, ctx: Context, method: str, event: dict[str, Any]) -> str:
        """Late opens release their own callbacks without reattaching to Settings."""
        doc = event["DocumentID"]
        if method == "openSettingPage":
            factory = self.page_factories[event["Key"]]
            self.pages[doc] = None
            try:
                pending = factory.on_open(ctx, OpenSettingPageOption(factory.key, doc))
                opened = await pending if inspect.isawaitable(pending) else pending
                if doc not in self.pages:
                    opened.page.dispose()
                    return ""
                self.pages[doc] = opened.page
                return json.dumps({"Data": opened.page.session.data})
            except BaseException:
                self.pages.pop(doc, None)
                raise
        page = self.pages.get(doc)
        if method == "releaseSettingPage":
            self.pages.pop(doc, None)
            if page:
                page.dispose()
        elif page and method == "settingPageReady":
            sequence = 1

            async def publish(data: str) -> bool:
                nonlocal sequence
                sequence += 1
                result = await self.invoke_method(
                    ctx, "UpdateSettingPage", {"option": {"Data": data, "DocumentID": doc, "Sequence": sequence}}
                )
                return bool(result["Success"])

            page.session.connect(publish)
            if page.on_mount:
                page.cleanup = page.on_mount(page.session)
        elif page:
            await page.session.dispatch(event)
        return ""

    def release_setting_pages(self) -> None:
        for page in self.pages.values():
            if page:
                page.dispose()
        self.pages.clear()
        self.page_factories.clear()

    async def on_get_dynamic_setting(
        self,
        ctx: Context,
        callback: Callable[[Context, str], PluginSettingDefinitionItem | Awaitable[PluginSettingDefinitionItem]],
    ) -> None:
        """Register dynamic setting callback"""
        callback_id = str(uuid.uuid4())
        self.get_dynamic_setting_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnGetDynamicSetting", {"callbackId": callback_id})

    async def on_deep_link(
        self,
        ctx: Context,
        callback: Callable[[Context, Dict[str, str]], Awaitable[None] | None],
    ) -> None:
        """Register deep link callback"""
        callback_id = str(uuid.uuid4())
        self.deep_link_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnDeepLink", {"callbackId": callback_id})

    async def on_unload(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        """Register unload callback"""
        callback_id = str(uuid.uuid4())
        self.unload_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnUnload", {"callbackId": callback_id})

    async def on_enter_plugin_query(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        callback_id = str(uuid.uuid4())
        self.enter_plugin_query_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnEnterPluginQuery", {"callbackId": callback_id})

    async def on_leave_plugin_query(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        callback_id = str(uuid.uuid4())
        self.leave_plugin_query_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnLeavePluginQuery", {"callbackId": callback_id})

    async def on_drag_out(self, ctx: Context, option: DragOutListenOption) -> DragOutListenResult:
        if option is None or option.callback is None:
            return DragOutListenResult(success=False)
        callback_id = str(uuid.uuid4())
        self.drag_out_callbacks[callback_id] = option.callback
        result = await self.invoke_method(ctx, "OnDragOut", {"callbackId": callback_id})
        return DragOutListenResult(success=isinstance(result, dict) and result.get("Success") is True)

    async def register_query_commands(self, ctx: Context, commands: list[MetadataCommand]) -> None:
        """Register query commands"""
        await self.invoke_method(
            ctx,
            "RegisterQueryCommands",
            {"commands": json.dumps([json.loads(command.to_json()) for command in commands])},
        )

    async def get_trigger_keywords(self, ctx: Context, option: GetTriggerKeywordsOption) -> GetTriggerKeywordsResult:
        """Read this plugin's effective triggers from core."""
        result = await self.invoke_method(ctx, "GetTriggerKeywords", {"option": json.dumps(option.to_dict())})
        return GetTriggerKeywordsResult.from_dict(result if isinstance(result, dict) else {})

    async def get_plugin_info(self, ctx: Context, option: GetPluginInfoOption) -> GetPluginInfoResult:
        result = await self.invoke_method(ctx, "GetPluginInfo", {"option": json.dumps(option.to_dict())})
        return GetPluginInfoResult.from_dict(result)

    async def acquire_keep_alive(self, ctx: Context, option: AcquireKeepAliveOption) -> AcquireKeepAliveResult:
        result = await self.invoke_method(
            ctx, "AcquireKeepAlive", {"option": json.dumps({"Reason": option.reason, "LeaseID": option.lease_id, "Key": option.key})}
        )
        return AcquireKeepAliveResult(bool(result["Success"]), result["LeaseID"], result["ErrMsg"])

    async def release_keep_alive(self, ctx: Context, option: ReleaseKeepAliveOption) -> ReleaseKeepAliveResult:
        result = await self.invoke_method(ctx, "ReleaseKeepAlive", {"option": json.dumps({"LeaseID": option.lease_id})})
        return ReleaseKeepAliveResult(bool(result["Success"]), result["ErrMsg"])

    async def register_trigger_keyword(self, ctx: Context, option: RegisterTriggerKeywordOption) -> RegisterTriggerKeywordResult:
        """Forward a typed trigger declaration and decode registration success."""
        result = await self.invoke_method(ctx, "RegisterTriggerKeyword", {"option": json.dumps(option.to_dict())})
        return RegisterTriggerKeywordResult(success=isinstance(result, dict) and result.get("Success") is True)

    async def unregister_trigger_keyword(self, ctx: Context, option: UnregisterTriggerKeywordOption) -> UnregisterTriggerKeywordResult:
        """Release this plugin's runtime trigger and its hint."""
        result = await self.invoke_method(ctx, "UnregisterTriggerKeyword", {"option": json.dumps(option.to_dict())})
        return UnregisterTriggerKeywordResult(success=isinstance(result, dict) and result.get("Success") is True)

    async def register_result_action(self, ctx: Context, option: RegisterResultActionOption) -> RegisterResultActionResult:
        async with self.result_action_mutation:
            callback = option.on_submit if option.action.type == "form" else option.handler
            if not callable(callback) or self.plugin_tools_stopping:
                return RegisterResultActionResult(err_msg="Result action callback unavailable")
            token = str(uuid.uuid4())
            action_id = option.action.id
            self.registered_result_actions[token] = copy(option)
            try:
                raw = await self.invoke_method(
                    ctx, "RegisterResultAction", {"option": json.dumps({"Action": option.action.to_dict(), "CallbackId": token})}
                )
                result = RegisterResultActionResult(raw["Success"], raw.get("ErrMsg", ""))
                if result.success and not self.plugin_tools_stopping:
                    self.remove_result_action(action_id)
                    self.result_action_ids[action_id] = token
                return result
            finally:
                if self.result_action_ids.get(action_id) != token:
                    self.registered_result_actions.pop(token, None)

    async def unregister_result_action(self, ctx: Context, option: UnregisterResultActionOption) -> UnregisterResultActionResult:
        async with self.result_action_mutation:
            action_id = option.id
            raw = await self.invoke_method(ctx, "UnregisterResultAction", {"option": json.dumps({"Id": action_id})})
            result = UnregisterResultActionResult(raw["Success"], raw.get("ErrMsg", ""))
            if result.success:
                self.remove_result_action(action_id)
            return result

    def remove_result_action(self, action_id: str) -> None:
        token = self.result_action_ids.pop(action_id, None)
        if token:
            self.registered_result_actions.pop(token, None)

    async def register_plugin_tool(self, ctx: Context, option: RegisterPluginToolOption) -> RegisterPluginToolResult:
        callback_id = str(uuid.uuid4())
        self.plugin_tool_callbacks[callback_id] = option.handler
        try:
            result = await self.invoke_method(
                ctx,
                "RegisterPluginTool",
                {"option": json.dumps({"Tool": option.tool.to_dict(), "CallbackId": callback_id})},
            )
            parsed = RegisterPluginToolResult.from_dict(result)
            if parsed.error:
                self.drop_plugin_tool_callback(option.tool.name, callback_id)
            else:
                self.plugin_tool_callback_ids[option.tool.name] = callback_id
            return parsed
        except Exception:
            self.drop_plugin_tool_callback(option.tool.name, callback_id)
            raise

    async def unregister_plugin_tool(self, ctx: Context, option: UnregisterPluginToolOption) -> UnregisterPluginToolResult:
        result = await self.invoke_method(ctx, "UnregisterPluginTool", {"option": json.dumps(option.to_dict())})
        parsed = UnregisterPluginToolResult.from_dict(result)
        callback_id = self.plugin_tool_callback_ids.get(option.name)
        if not parsed.error and callback_id:
            self.drop_plugin_tool_callback(option.name, callback_id)
        return parsed

    async def list_plugin_tools(self, ctx: Context, option: ListPluginToolsOption) -> ListPluginToolsResult:
        result = await self.invoke_method(ctx, "ListPluginTools", {"option": json.dumps(option.to_dict() if option else {})})
        return ListPluginToolsResult.from_dict(result)

    async def invoke_plugin_tool(self, ctx: Context, option: InvokePluginToolOption) -> InvokePluginToolResult:
        result = await self.invoke_method(
            ctx,
            "InvokePluginTool",
            {
                "option": json.dumps(option.to_dict()),
                "PluginToolCallId": ctx.values.get("PluginToolCallId", ""),
            },
        )
        return InvokePluginToolResult.from_dict(result)

    def drop_plugin_tool_callback(self, name: str, callback_id: str) -> None:
        self.plugin_tool_callbacks.pop(callback_id, None)
        if self.plugin_tool_callback_ids.get(name) == callback_id:
            self.plugin_tool_callback_ids.pop(name, None)

    async def stop_plugin_tools(self) -> None:
        """Drain real handlers before unload, even when Core already stopped waiting."""
        self.plugin_tools_stopping = True
        if self.plugin_tool_calls:
            await asyncio.gather(*tuple(self.plugin_tool_calls), return_exceptions=True)

    async def ai_chat_stream(
        self,
        ctx: Context,
        model: AIModel,
        conversations: list[Conversation],
        callback: ChatStreamCallback,
        options: ChatOptions | None = None,
    ) -> None:
        """Stream a chat from a Wox AI model. The model is required."""
        if model is None or not model.provider or not model.name:
            raise ValueError("ai_chat_stream requires a model with provider and name")
        callback_id = str(uuid.uuid4())
        self.llm_stream_callbacks[callback_id] = callback
        try:
            await self.invoke_method(
                ctx,
                "AIChatStream",
                {
                    "callbackId": callback_id,
                    "model": {
                        "Name": model.name,
                        "Provider": model.provider,
                        "ProviderAlias": model.provider_alias,
                    },
                    "conversations": [conversation.to_core_dict() for conversation in conversations],
                    "options": options.to_core_dict() if options is not None else {},
                },
            )
        except (Exception, asyncio.CancelledError):
            # Failed or cancelled requests may never receive a terminal stream event.
            self.llm_stream_callbacks.pop(callback_id, None)
            raise

    async def on_mru_restore(
        self,
        ctx: Context,
        callback: Callable[[Context, MRUData], Optional[Result] | Awaitable[Optional[Result]]],
    ) -> None:
        """Register MRU restore callback"""
        callback_id = str(uuid.uuid4())
        self.mru_restore_callbacks[callback_id] = callback
        await self.invoke_method(ctx, "OnMRURestore", {"callbackId": callback_id})

    async def get_updatable_result(self, ctx: Context, result_id: str) -> Optional[UpdatableResult]:
        """Get the current state of a result that is displayed in the UI"""
        response = await self.invoke_method(ctx, "GetUpdatableResult", {"resultId": result_id})
        if response is None:
            return None

        if isinstance(response, str):
            response = json.loads(response)

        # Parse the response into UpdatableResult
        # The response is a dict with optional fields
        updatable_result = UpdatableResult(id=result_id)

        if response.get("Payloads") is not None:
            updatable_result.payloads = [QueryResultPayload.from_dict(p) for p in response["Payloads"]]
        if "Title" in response:
            updatable_result.title = response["Title"]
        if "SubTitle" in response:
            updatable_result.sub_title = response["SubTitle"]
        if "Icon" in response:
            updatable_result.icon = WoxImage.from_json(json.dumps(response["Icon"]))
        if "Tails" in response:
            from wox_plugin import ResultTail

            updatable_result.tails = [ResultTail.from_json(json.dumps(tail)) for tail in response["Tails"]]
        if "Preview" in response:
            from wox_plugin import WoxPreview

            updatable_result.preview = WoxPreview.from_json(json.dumps(response["Preview"]))
        if "Actions" in response:
            from wox_plugin import ResultAction

            actions = [ResultAction.from_json(json.dumps(action)) for action in response["Actions"]]
            bucket = self.result_actions.for_context(ctx, result_id)
            callbacks = bucket.results.get(result_id, {}) if bucket is not None else {}
            for action in actions:
                cached = callbacks.get(action.id)
                if action.type == ResultActionType.FORM:
                    action.on_submit = (
                        getattr(cached, "on_submit", None) if getattr(cached, "type", None) == ResultActionType.FORM else None
                    )
                else:
                    action.action = getattr(cached, "action", None) if getattr(cached, "type", None) != ResultActionType.FORM else None
            updatable_result.actions = actions

        return updatable_result

    async def update_result(self, ctx: Context, result: UpdatableResult) -> bool:
        """Update a query result that is currently displayed in the UI"""
        callbacks = self.result_actions.for_context(ctx, result.id)
        previous_preview = callbacks.previews.get(result.id) if callbacks is not None else None
        previous_id = previous_preview[0] if previous_preview else ""
        changing_preview = result.preview is not None and previous_id != result.preview.wox_view_id
        if callbacks is not None:
            callbacks.cache(result, preserve_callbacks=True, ctx=ctx, api=self, defer_preview_release=changing_preview)
        elif result.actions:
            await logger.warning(
                ctx.get_trace_id(),
                "UpdateResult could not cache actions: "
                "query scope is missing, ambiguous or released; preserve the original query Context (SessionId/QueryId)",
            )

        staged_preview = callbacks.previews.get(result.id) if callbacks is not None else None
        accepted = False
        try:
            response = await self.invoke_method(ctx, "UpdateResult", {"result": result.to_json()})
            accepted = bool(response) if response is not None else False
            return accepted
        finally:
            if changing_preview and callbacks is not None:
                if accepted or callbacks.previews.get(result.id) is not staged_preview or not callbacks.active:
                    if previous_preview and previous_preview[2] is not None:
                        previous_preview[2].release()
                else:
                    if staged_preview and staged_preview[2] is not None:
                        staged_preview[2].release()
                    if previous_preview:
                        callbacks.previews[result.id] = previous_preview
                    else:
                        callbacks.previews.pop(result.id, None)

    async def update_plugin_preview(self, ctx: Context, option: UpdatePluginPreviewOption) -> UpdatePluginPreviewResult:
        response = await self.invoke_method(
            ctx, "UpdatePluginPreview", {"option": json.dumps({"Preview": json.loads(option.preview.to_json())})}
        )
        return UpdatePluginPreviewResult(success=isinstance(response, dict) and bool(response.get("Success")))

    async def update_plugin_preview_data(self, ctx: Context, option: UpdatePluginPreviewDataOption) -> UpdatePluginPreviewDataResult:
        payload = {"WoxViewID": option.wox_view_id, "WoxViewNodeKey": option.wox_view_node_key, "WoxViewData": option.wox_view_data}
        response = await self.invoke_method(ctx, "UpdatePluginPreviewData", {"option": json.dumps(payload)})
        return UpdatePluginPreviewDataResult(success=isinstance(response, dict) and bool(response.get("Success")))

    async def remove_result(self, ctx: Context, option: RemoveResultOption) -> RemoveResultResult:
        """Remove a visible result and its host callbacks when core accepts it."""
        response = await self.invoke_method(
            ctx,
            "RemoveResult",
            {
                "option": json.dumps(
                    {
                        "ResultId": option.result_id,
                        "SelectedResultId": option.selected_result_id,
                    }
                )
            },
        )
        success = isinstance(response, dict) and bool(response.get("Success"))
        if success:
            callbacks = self.result_actions.for_context(ctx, option.result_id)
            if callbacks is not None:
                callbacks.remove_preview(option.result_id)
                callbacks.results.pop(option.result_id, None)
        return RemoveResultResult(success=success)

    async def push_results(self, ctx: Context, query: Query, results: list[Result]) -> bool:
        """Push additional results for the current query"""
        callbacks = self.result_actions.find(query.session_id, query.id, "")
        if callbacks is not None:
            for result in results:
                callbacks.cache(result, ctx=ctx, api=self)

        results_payload = [json.loads(result.to_json()) for result in results]
        response = await self.invoke_method(
            ctx,
            "PushResults",
            {
                "query": query.to_json(),
                "results": results_payload,
            },
        )
        return bool(response) if response is not None else False

    async def refresh_query(self, ctx: Context, param: RefreshQueryParam) -> None:
        """Re-execute the current query with the existing query text"""
        params: Dict[str, bool | str] = {
            "PreserveSelectedIndex": param.preserve_selected_index,
        }
        if param.selected_result_id:
            params["selectedResultId"] = param.selected_result_id
        await self.invoke_method(ctx, "RefreshQuery", params)

    async def copy(self, ctx: Context, params: Any) -> None:
        """Copy text or image to system clipboard"""
        await self.invoke_method(
            ctx,
            "Copy",
            {
                "type": params.type,
                "text": params.text,
                "woxImage": (json.dumps(params.wox_image) if params.wox_image else ""),
            },
        )

    async def paste(self, ctx: Context, option: PasteOption) -> PasteResult:
        """Paste into the window active before Wox opened."""
        response = await self.invoke_method(ctx, "Paste", {"option": json.dumps(option.to_dict())})
        if not isinstance(response, dict):
            return PasteResult(errmsg="invalid paste response")
        return PasteResult(success=bool(response.get("Success")), errmsg=str(response.get("ErrMsg") or ""))

    async def screenshot(self, ctx: Context, option: ScreenshotOption) -> ScreenshotResult:
        """Start the built-in screenshot workflow."""
        # The Python SDK exposes snake_case dataclass fields, while core accepts the public JSON
        # option names. Serializing through to_dict keeps future screenshot fields explicit instead
        # of silently dropping everything at the host boundary.
        option_payload = option.to_dict() if hasattr(option, "to_dict") else {}
        response = await self.invoke_method(
            ctx,
            "Screenshot",
            {
                # Keep options as one JSON object so future fields do not change the method signature.
                "option": json.dumps(option_payload),
            },
        )

        if not isinstance(response, dict):
            return ScreenshotResult(success=False, errmsg="invalid screenshot response")

        return ScreenshotResult(
            success=bool(response.get("Success", False)),
            screenshot_path=str(response.get("ScreenshotPath", "") or ""),
            errmsg=str(response.get("ErrMsg", "") or ""),
        )

    async def get_cache_folder(self, ctx: Context) -> str:
        """Get this plugin's dedicated cache directory."""
        result = await self.invoke_method(ctx, "GetCacheFolder", {})
        return str(result) if result is not None else ""

    async def get_theme_colors(self, ctx: Context, option: Optional[GetThemeColorsOption] = None) -> GetThemeColorsResult:
        """Current launcher palette as opaque #RRGGBB colors."""
        option_payload = option.to_dict() if option is not None and hasattr(option, "to_dict") else {}
        response = await self.invoke_method(
            ctx,
            "GetThemeColors",
            {"option": json.dumps(option_payload)},
        )
        if not isinstance(response, dict):
            return GetThemeColorsResult()
        return GetThemeColorsResult.from_dict(response)

    async def get_os_permission_status(self, ctx: Context, option: OSPermissionOption) -> OSPermissionResult:
        response = await self.invoke_method(ctx, "GetOSPermissionStatus", {"option": json.dumps(option.to_dict())})
        return OSPermissionResult(status=response["Status"])

    async def request_os_permission(self, ctx: Context, option: OSPermissionOption) -> OSPermissionResult:
        response = await self.invoke_method(ctx, "RequestOSPermission", {"option": json.dumps(option.to_dict())})
        return OSPermissionResult(status=response["Status"])

    async def read_file(self, ctx: Context, option: ReadFileOption) -> ReadFileResult:
        response = await self.invoke_method(ctx, "ReadFile", {"option": json.dumps(option.to_dict())})
        return ReadFileResult.from_dict(response if isinstance(response, dict) else {})

    async def start_http_request(self, ctx: Context, option: StartHttpRequestOption) -> StartHttpRequestResult:
        callback_id = str(uuid.uuid4()) if option.on_event is not None else ""
        if callback_id and option.on_event is not None:
            self.http_request_callbacks[callback_id] = option.on_event
        try:
            response = await self.invoke_method(
                ctx,
                "StartHttpRequest",
                {"option": json.dumps(option.to_dict()), "callbackId": callback_id},
            )
            result = StartHttpRequestResult.from_dict(response if isinstance(response, dict) else {})
            if callback_id and (not result.success or result.already_running):
                self.http_request_callbacks.pop(callback_id, None)
            return result
        except Exception:
            if callback_id:
                self.http_request_callbacks.pop(callback_id, None)
            raise

    async def cancel_http_request(self, ctx: Context, option: CancelHttpRequestOption) -> CancelHttpRequestResult:
        response = await self.invoke_method(ctx, "CancelHttpRequest", {"option": json.dumps(option.to_dict())})
        return CancelHttpRequestResult.from_dict(response if isinstance(response, dict) else {})

    async def get_http_request_status(self, ctx: Context, option: GetHttpRequestStatusOption) -> GetHttpRequestStatusResult:
        response = await self.invoke_method(ctx, "GetHttpRequestStatus", {"option": json.dumps(option.to_dict())})
        return GetHttpRequestStatusResult.from_dict(response if isinstance(response, dict) else {})

    async def get_clipboard_revision(self, ctx: Context, option: Optional[GetClipboardRevisionOption] = None) -> GetClipboardRevisionResult:
        payload = option.to_dict() if option is not None else {}
        response = await self.invoke_method(ctx, "GetClipboardRevision", {"option": json.dumps(payload)})
        return GetClipboardRevisionResult.from_dict(response if isinstance(response, dict) else {})

    async def copy_if_unchanged(self, ctx: Context, option: CopyIfUnchangedOption) -> CopyIfUnchangedResult:
        response = await self.invoke_method(ctx, "CopyIfUnchanged", {"option": json.dumps(option.to_dict())})
        return CopyIfUnchangedResult.from_dict(response if isinstance(response, dict) else {})

    async def speak_text(self, ctx: Context, option: SpeakTextOption) -> SpeakTextResult:
        callback_id = str(uuid.uuid4()) if option.on_event is not None else ""
        if callback_id and option.on_event is not None:
            self.speech_callbacks[callback_id] = option.on_event
        try:
            response = await self.invoke_method(
                ctx,
                "SpeakText",
                {"option": json.dumps(option.to_dict()), "callbackId": callback_id},
            )
            result = SpeakTextResult.from_dict(response if isinstance(response, dict) else {})
            if callback_id and not result.success:
                self.speech_callbacks.pop(callback_id, None)
            return result
        except Exception:
            if callback_id:
                self.speech_callbacks.pop(callback_id, None)
            raise

    async def stop_speech(self, ctx: Context, option: Optional[StopSpeechOption] = None) -> StopSpeechResult:
        payload = option.to_dict() if option is not None else {}
        response = await self.invoke_method(ctx, "StopSpeech", {"option": json.dumps(payload)})
        return StopSpeechResult.from_dict(response if isinstance(response, dict) else {})

    async def list_speech_voices(self, ctx: Context, option: Optional[ListSpeechVoicesOption] = None) -> ListSpeechVoicesResult:
        payload = option.to_dict() if option is not None else {}
        response = await self.invoke_method(ctx, "ListSpeechVoices", {"option": json.dumps(payload)})
        return ListSpeechVoicesResult.from_dict(response if isinstance(response, dict) else {})

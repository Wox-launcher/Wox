"""
Wox Public API

This module defines the PublicAPI protocol that provides methods for plugins
to interact with Wox. The API is passed to plugins during initialization
and provides access to UI control, settings, logging, and more.
"""

from dataclasses import dataclass
from typing import Awaitable, Callable, Dict, List, Literal, Optional, Protocol, TypedDict

from .models.plugin_storage import (
    ListSettingsOption,
    ListSettingsResult,
    SetSettingsOption,
    SetSettingsResult,
    GetDataFolderOption,
    GetDataFolderResult,
    ReadDataFileOption,
    ReadDataFileResult,
    WriteDataFileOption,
    WriteDataFileResult,
    DeleteDataFileOption,
    DeleteDataFileResult,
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
)
from .models.search import MatchStringsOption, MatchStringsResult
from .models.hotkey import OnHotkeyOption, OnHotkeyResult
from .models.ai import AIModel, ChatOptions, ChatStreamCallback, Conversation
from .models.attention import MarkAttentionReadOption, MarkAttentionReadResult, PushAttentionRequest
from .models.context import Context
from .woxview import RegisterSettingPageOption, RegisterSettingPageResult, UnregisterSettingPageOption, UnregisterSettingPageResult
from .models.window import CreateWindowOption, CreateWindowResult
from .models.woxview import WoxViewScatterChartPropsPointsItem
from .models.log import LogLevel
from .models.mru import MRUData
from .models.preview import WoxPreview
from .models.plugin_info import GetPluginInfoOption, GetPluginInfoResult
from .models.query import ChangeQueryParam, CopyParams, MetadataCommand, Query, RefreshQueryParam
from .models.result import Result, UpdatableResult  # noqa: F401
from .models.setting import PluginSettingDefinitionItem
from .models.toolbar_msg import ToolbarMsg
from .models.confirm import ConfirmOption, ConfirmResult
from .models.toast_msg import ShowToastMsgOption, ShowToastMsgResult
from .models.drag_out import (
    DragOutListenOption,
    DragOutListenResult,
)
from .models.fs import ReadFileOption, ReadFileResult
from .models.http import (
    CancelHttpRequestOption,
    CancelHttpRequestResult,
    GetHttpRequestStatusOption,
    GetHttpRequestStatusResult,
    StartHttpRequestOption,
    StartHttpRequestResult,
)
from .models.clipboard import (
    CopyIfUnchangedOption,
    CopyIfUnchangedResult,
    GetClipboardRevisionOption,
    GetClipboardRevisionResult,
)
from .models.speech import (
    ListSpeechVoicesOption,
    ListSpeechVoicesResult,
    SpeakTextOption,
    SpeakTextResult,
    StopSpeechOption,
    StopSpeechResult,
)
from .models.lifecycle import (
    AcquireKeepAliveOption,
    AcquireKeepAliveResult,
    ReleaseKeepAliveOption,
    ReleaseKeepAliveResult,
)
from .models.trigger_keyword import (
    GetTriggerKeywordsOption,
    GetTriggerKeywordsResult,
    RegisterTriggerKeywordOption,
    RegisterTriggerKeywordResult,
    UnregisterTriggerKeywordOption,
    UnregisterTriggerKeywordResult,
)
from .models.result_action import (
    RegisterResultActionOption,
    RegisterResultActionResult,
    UnregisterResultActionOption,
    UnregisterResultActionResult,
)
from .models.plugin_tool import (
    InvokePluginToolOption,
    InvokePluginToolResult,
    ListPluginToolsOption,
    ListPluginToolsResult,
    RegisterPluginToolOption,
    RegisterPluginToolResult,
    UnregisterPluginToolOption,
    UnregisterPluginToolResult,
)


@dataclass
class RemoveResultOption:
    """Result to remove and optional remaining result to select."""

    result_id: str
    selected_result_id: str = ""


@dataclass
class RemoveResultResult:
    """Whether the visible result was removed."""

    success: bool = False


@dataclass
class UpdatePluginPreviewOption:
    preview: WoxPreview


@dataclass
class UpdatePluginPreviewResult:
    success: bool = False


class WoxViewLineChartData(TypedDict, total=False):
    values: list[float]
    pointLabels: list[str]


class WoxViewScatterChartData(TypedDict, total=False):
    points: list[WoxViewScatterChartPropsPointsItem]
    pointRadii: list[float]


@dataclass
class UpdatePluginPreviewDataOption:
    wox_view_id: str
    wox_view_node_key: str
    wox_view_data: WoxViewLineChartData | WoxViewScatterChartData


@dataclass
class UpdatePluginPreviewDataResult:
    success: bool = False


@dataclass
class PasteOption(CopyParams):
    """The text or image to paste."""

    def to_dict(self) -> Dict[str, object]:
        return {"type": self.type, "text": self.text, "woxImage": self.wox_image}


@dataclass
class PasteResult:
    """Whether the paste shortcut was sent after verifying focus."""

    success: bool = False
    errmsg: str = ""


@dataclass
class ScreenshotOption:
    """
    Options for the built-in screenshot workflow.
    """

    hide_annotation_toolbar: bool = False
    auto_confirm: bool = False

    def to_dict(self) -> Dict[str, bool]:
        """
        Convert Pythonic field names to the public API JSON fields expected by Wox core.
        """

        return {
            "HideAnnotationToolbar": self.hide_annotation_toolbar,
            "AutoConfirm": self.auto_confirm,
        }


@dataclass
class ScreenshotResult:
    """
    Result of a plugin-triggered screenshot workflow.
    """

    success: bool = False
    screenshot_path: str = ""
    errmsg: str = ""


OSPermission = Literal["microphone"]
OSPermissionStatus = Literal["granted", "notDetermined", "denied", "restricted", "unsupported"]


@dataclass
class OSPermissionOption:
    """Optional plain text or plugin i18n key shown before the first system permission prompt."""

    permission: OSPermission
    reason: str = ""

    def to_dict(self) -> Dict[str, object]:
        data: Dict[str, object] = {"Permission": self.permission}
        if self.reason:
            data["Reason"] = self.reason
        return data


@dataclass
class OSPermissionResult:
    status: OSPermissionStatus


@dataclass
class GetThemeColorsOption:
    """
    Reserved so later theme-color filters can be added without a new API.

    Requires Wox >= 2.4.5.
    """

    def to_dict(self) -> Dict[str, object]:
        return {}


@dataclass
class GetThemeColorsResult:
    """
    Opaque launcher colors for plugin-authored HTML.

    Requires Wox >= 2.4.5. Values are #RRGGBB with no alpha.
    """

    background: str = ""
    text: str = ""
    secondary_text: str = ""
    border: str = ""
    accent: str = ""
    accent_text: str = ""
    selection: str = ""
    dark: bool = False

    @classmethod
    def from_dict(cls, data: Optional[Dict[str, object]] = None) -> "GetThemeColorsResult":
        payload = data or {}
        return cls(
            background=str(payload.get("Background", "") or ""),
            text=str(payload.get("Text", "") or ""),
            secondary_text=str(payload.get("SecondaryText", "") or ""),
            border=str(payload.get("Border", "") or ""),
            accent=str(payload.get("Accent", "") or ""),
            accent_text=str(payload.get("AccentText", "") or ""),
            selection=str(payload.get("Selection", "") or ""),
            dark=bool(payload.get("Dark", False)),
        )


@dataclass
class SetSettingOption:
    """
    Controls how a plugin setting is persisted.

    Requires Wox >= 2.4.0.
    """

    key: str
    value: str
    platform_specific: bool = False
    is_local: bool = False

    def to_dict(self) -> Dict[str, object]:
        """Convert Pythonic field names to the public API JSON fields expected by Wox core."""

        return {
            "Key": self.key,
            "Value": self.value,
            "PlatformSpecific": self.platform_specific,
            "IsLocal": self.is_local,
        }


@dataclass
class SetSettingResult:
    """
    Result of persisting a plugin setting.

    Requires Wox >= 2.4.0.
    """

    success: bool = False
    errmsg: str = ""


class PublicAPI(Protocol):
    """
    Public API interface for Wox plugins.

    This Protocol defines all the methods that plugins can use to
    interact with Wox. The API instance is provided during plugin
    initialization via PluginInitParams.

    Method categories:
        - UI Control: create_window, show_app, hide_app, is_visible, show_toast_msg, notify, push_attention, mark_attention_read
        - Query: change_query, refresh_query, push_results, register_query_commands,
          register_trigger_keyword, unregister_trigger_keyword
        - Settings: get_setting, set_setting, save_setting, on_setting_changed, on_get_dynamic_setting
        - Logging: log
        - Internationalization: get_translation
        - Results: get_updatable_result, update_result
        - AI: ai_chat_stream
        - MRU: on_mru_restore
        - Callbacks: on_hotkey, on_unload, on_deep_link, on_enter_plugin_query, on_leave_plugin_query, on_drag_out
        - Plugin tools: register_plugin_tool, unregister_plugin_tool, list_plugin_tools, invoke_plugin_tool
        - Toolbar: show_toolbar_msg, clear_toolbar_msg
        - Clipboard: copy
        - Screenshot: screenshot
        - Cache: get_cache_folder
        - Theme: get_theme_colors

    Example:
        class MyPlugin:
            async def init(self, ctx: Context, params: PluginInitParams) -> None:
                self.api = params.api

                # Register callbacks
                await self.api.on_setting_changed(ctx, self._on_setting_changed)
                await self.api.on_unload(ctx, self._on_unload)

            async def query(self, ctx: Context, query: Query) -> QueryResponse:
                # QueryResponse requires Wox >= 2.0.4. Return List[Result]
                # instead when supporting older Wox releases.
                # Use API methods
                await self.api.log(ctx, LogLevel.INFO, "Processing query")
                return QueryResponse(results=results)
    """

    async def change_query(self, ctx: Context, query: ChangeQueryParam) -> None:
        """
        Change the current query in Wox.

        This method allows you to programmatically change what query
        is active in Wox. Useful for:
        - Implementing search suggestions
        - Chain queries together
        - Navigate between query types

        Args:
            ctx: Context
            query: New query parameters (type and content)

        Example:
            # Change to a text input query
            await api.change_query(ctx, ChangeQueryParam(
                query_type=QueryType.INPUT,
                query_text="new search text"
            ))

            # Change to a selection query
            await api.change_query(ctx, ChangeQueryParam(
                query_type=QueryType.SELECTION,
                query_selection=Selection(
                    type=SelectionType.TEXT,
                    text="selected text"
                )
            ))
        """
        ...

    async def hide_app(self, ctx: Context) -> None:
        """
        Hide the Wox window.

        Closes the Wox UI. This is useful after completing an action
        where the user doesn't need to see Wox anymore.

        Args:
            ctx: Context

        Example:
            async def my_action(action_ctx: ActionContext):
                # Do something
                await perform_task()

                # Hide Wox
                await api.hide_app(ctx)
        """
        ...

    async def show_app(self, ctx: Context) -> None:
        """
        Show the Wox window.

        Opens the Wox UI. Useful for bringing Wox to the foreground
        or re-showing it after hiding.

        Args:
            ctx: Context

        Example:
            # Show Wox with all text selected
            await api.show_app(ctx)
        """
        ...

    async def is_visible(self, ctx: Context) -> bool:
        """
        Check whether the context's session is visible. If the session is
        unknown, report primary launcher visibility; secondary panels do not
        count toward that fallback.

        This is useful for plugins that perform periodic updates
        (e.g., CPU/memory monitoring) to avoid wasting resources
        when the window is hidden.

        Args:
            ctx: Context

        Returns:
            bool: True if visible, False if hidden

        Example:
            async def refresh_data(ctx: Context):
                if not await api.is_visible(ctx):
                    return  # Skip update, window is hidden

                # Update data...
                await update_display()
        """
        ...

    async def notify(self, ctx: Context, message: str) -> None:
        """
        Show a notification message. Deprecated: use show_toast_msg.

        Displays a system notification to the user. Useful for
        async operations where the result is shown later.

        Args:
            ctx: Context
            message: Message text to display (supports i18n keys)

        Example:
            await api.notify(ctx, "Download complete!")
            await api.notify(ctx, "i18n:plugin.download_complete")
        """
        ...

    async def create_window(self, ctx: Context, option: CreateWindowOption) -> CreateWindowResult:
        """Create a hidden WoxView window with an instance-bound content API."""
        ...

    async def confirm(self, ctx: Context, option: ConfirmOption) -> ConfirmResult:
        """Set prevent_hide_after_action and proceed only when confirmed is True."""
        ...

    async def show_toast_msg(self, ctx: Context, option: ShowToastMsgOption) -> ShowToastMsgResult:
        """Show an independent transient notification. Requires Wox 2.5.0."""
        ...

    async def push_attention(self, ctx: Context, request: PushAttentionRequest) -> None:
        """
        Push a persistent attention item into Wox.

        Unlike notify(), this survives until the user handles it. Wox stores the
        item, shows an unread badge near the query box, and opens the attention
        inbox when the badge is clicked.
        """
        ...

    async def mark_attention_read(self, ctx: Context, option: MarkAttentionReadOption) -> MarkAttentionReadResult:
        """Mark this plugin's item as read without executing its action."""
        ...

    async def show_toolbar_msg(self, ctx: Context, msg: ToolbarMsg) -> None:
        """
        Show or update a toolbar message for the current plugin.

        Each plugin has one current message per window; any new message replaces it.
        Only the current message's id can be cleared.
        Messages disappear after 10 seconds by default; updating resets the timer.
        Set is_persist=True for messages cleared explicitly or on context exit.
        Context includes a trigger or single-plugin scoped query, or the selected
        plugin result in a global or other multi-plugin query. Switching between
        the same plugin's results preserves its message, including across query
        refreshes. Selection changes hold the previous message briefly while results
        settle. Global text searches show messages only after an action on the plugin's
        result. Preserve callback context for asynchronous work, and name the relevant
        object because an earlier update may arrive after returning to the same plugin.

        Args:
            ctx: Context
            msg: Toolbar msg payload to display in the launcher toolbar
        """
        ...

    async def clear_toolbar_msg(self, ctx: Context, toolbar_msg_id: str) -> None:
        """
        Clear a toolbar msg by id.

        Args:
            ctx: Context
            toolbar_msg_id: Id of the plugin's current message in this session
        """
        ...

    async def log(self, ctx: Context, level: LogLevel, msg: str) -> None:
        """
        Write log message.

        Logs a message at the specified level. Logs are written
        to the Wox log file and can be viewed for debugging.

        Args:
            ctx: Context
            level: Log level (INFO, ERROR, DEBUG, WARNING)
            msg: Message to log

        Example:
            await api.log(ctx, LogLevel.INFO, "Plugin initialized")
            await api.log(ctx, LogLevel.ERROR, f"Failed to load: {error}")
            await api.log(ctx, LogLevel.DEBUG, f"Processing item {i}")
        """
        ...

    async def get_translation(self, ctx: Context, key: str) -> str:
        """
        Get translation for a key.

        Returns the translated string for the given i18n key.
        Falls back to the key if no translation is found.

        Args:
            ctx: Context
            key: Translation key (e.g., "plugin.title", "plugin.error")

        Returns:
            str: Translated string or the key if not found

        Example:
            title = await api.get_translation(ctx, "plugin.title")
            error = await api.get_translation(ctx, "plugin.error.not_found")
        """
        ...

    async def get_setting(self, ctx: Context, key: str) -> str:
        """
        Get setting value.

        Retrieves the current value for a setting key, preferring the current
        platform's value. Returns an empty string if the key is absent.

        Args:
            ctx: Context
            key: Setting key defined in your plugin settings

        Returns:
            str: Current setting value, or an empty string if absent

        Example:
            api_key = await api.get_setting(ctx, "api_key")
            enabled = await api.get_setting(ctx, "enabled")
            is_enabled = enabled.lower() == "true"
        """
        ...

    async def save_setting(self, ctx: Context, key: str, value: str, is_platform_specific: bool) -> None:
        """
        Save setting value.

        Deprecated:
            Use set_setting. This method remains available for plugins that
            support Wox before 2.4.0.

        Stores a setting value. If is_platform_specific is True,
        the value is stored separately for each platform.

        Args:
            ctx: Context
            key: Setting key
            value: Value to store
            is_platform_specific: Whether to store per-platform

        Example:
            # Save a regular setting
            await api.save_setting(ctx, "username", "john", False)

            # Save platform-specific setting
            await api.save_setting(ctx, "path", "/usr/local/bin", True)
        """
        ...

    async def list_settings(self, ctx: Context, option: ListSettingsOption) -> ListSettingsResult:
        """List a page of stored plugin records by prefix."""
        ...

    async def set_settings(self, ctx: Context, option: SetSettingsOption) -> SetSettingsResult:
        """Apply a conditional batch of plugin settings in one local transaction."""
        ...

    async def match_strings(self, ctx: Context, option: MatchStringsOption) -> MatchStringsResult:
        """Score the candidates in input order using launcher search preferences."""
        ...

    async def get_data_folder(self, ctx: Context, option: GetDataFolderOption) -> GetDataFolderResult:
        """Return the persistent directory under the active user data root."""
        ...

    async def read_data_file(self, ctx: Context, option: ReadDataFileOption) -> ReadDataFileResult:
        """Read a UTF-8 or base64 binary file inside the plugin's persistent DataFolder."""
        ...

    async def write_data_file(self, ctx: Context, option: WriteDataFileOption) -> WriteDataFileResult:
        """Atomically write UTF-8 or base64 binary data inside the plugin's persistent DataFolder."""
        ...

    async def delete_data_file(self, ctx: Context, option: DeleteDataFileOption) -> DeleteDataFileResult:
        """Delete a file inside the plugin's persistent DataFolder and release any synced cloud ref."""
        ...

    async def list_data_files(self, ctx: Context, option: ListDataFilesOption) -> ListDataFilesResult:
        """List files stored inside the plugin's persistent DataFolder."""
        ...

    async def copy_file_to_data(self, ctx: Context, option: CopyFileToDataOption) -> CopyFileToDataResult:
        """Copy an authorized host file into the plugin's persistent DataFolder."""
        ...

    async def ensure_data_file(self, ctx: Context, option: EnsureDataFileOption) -> EnsureDataFileResult:
        """Ensure a synced DataFolder file is locally available, downloading on demand if needed."""
        ...

    async def sync_data_file(self, ctx: Context, option: SyncDataFileOption) -> SyncDataFileResult:
        """Enqueue an existing regular file in the plugin's DataFolder for cloud blob sync."""
        ...

    async def open_data_file(self, ctx: Context, option: OpenDataFileOption) -> OpenDataFileResult:
        """Open or reveal a regular file inside the plugin's DataFolder."""
        ...

    async def set_setting(self, ctx: Context, option: SetSettingOption) -> SetSettingResult:
        """
        Save a setting with explicit platform and device-local behavior.

        Requires Wox >= 2.4.0. Set plugin.json MinWoxVersion to at least
        2.4.0 before using this method.
        """
        ...

    async def on_hotkey(self, ctx: Context, option: OnHotkeyOption) -> OnHotkeyResult:
        """Subscribe once during init to global hotkeys declared in settings."""
        raise NotImplementedError

    async def on_setting_changed(
        self,
        ctx: Context,
        callback: Callable[[Context, str, str], Awaitable[None] | None],
    ) -> None:
        """
        Register setting change callback.

        The callback is invoked whenever a setting value changes.
        Use this to react to setting changes in real-time.

        Args:
            ctx: Context
            callback: Function called when setting changes
                    Receives: (context, key, new_value)

        Example:
            async def _on_setting_changed(ctx: Context, key: str, value: str):
                if key == "api_key":
                    self.api_key = value
                    await self.reload_data()

            await api.on_setting_changed(ctx, self._on_setting_changed)
        """
        ...

    async def register_setting_page(self, ctx: Context, option: RegisterSettingPageOption) -> RegisterSettingPageResult: ...

    async def unregister_setting_page(self, ctx: Context, option: UnregisterSettingPageOption) -> UnregisterSettingPageResult: ...

    async def on_get_dynamic_setting(
        self,
        ctx: Context,
        callback: Callable[[Context, str], PluginSettingDefinitionItem | Awaitable[PluginSettingDefinitionItem]],
    ) -> None:
        """
        Register dynamic setting callback.

        Dynamic settings are generated at runtime based on current
        state. The callback is invoked when Wox needs to display
        the setting.

        Args:
            ctx: Context
            callback: Function that returns the setting definition
                    Receives: (context, key)
                    Returns: PluginSettingDefinitionItem

        Example:
            async def _on_get_dynamic_setting(ctx: Context, key: str):
                if key == "dynamic_select":
                    options = [
                        {"label": "Option 1", "value": "opt1"},
                        {"label": "Option 2", "value": "opt2"},
                    ]
                    return create_select_setting(key, "Choose", options)

            await api.on_get_dynamic_setting(ctx, self._on_get_dynamic_setting)
        """
        ...

    async def on_deep_link(
        self,
        ctx: Context,
        callback: Callable[[Context, Dict[str, str]], Awaitable[None] | None],
    ) -> None:
        """
        Register deep link callback.

        Deep links allow external apps/websites to invoke your plugin
        with parameters. The callback receives the arguments. The plugin must
        declare the deep link feature.

        Args:
            ctx: Context
            callback: Function called when deep link is received
                    Receives: (context, arguments_dict)

        Example:
            # Deep link URL: wox://plugin/<plugin-id>?action=open&id=123
            async def _on_deep_link(ctx: Context, args: Dict[str, str]):
                action = args.get("action")
                item_id = args.get("id")
                if action == "open" and item_id:
                    await self.open_item(item_id)

            await api.on_deep_link(ctx, self._on_deep_link)
        """
        ...

    async def on_unload(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        """
        Register unload callback.

        The callback is invoked when the plugin is being unloaded
        (e.g., Wox is shutting down or reloading plugins). Use this
        to clean up resources.

        Args:
            ctx: Context
            callback: Function called on unload

        Example:
            async def _on_unload(ctx: Context):
                # Save state
                await self.save_state()

                # Stop background tasks
                self.stop_tasks()

                # Close connections
                await self.close_connections()

            await api.on_unload(ctx, self._on_unload)
        """
        ...

    async def on_enter_plugin_query(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        """
        Register a callback for entering this plugin query context.
        """
        ...

    async def on_leave_plugin_query(self, ctx: Context, callback: Callable[[Context], Awaitable[None] | None]) -> None:
        """
        Register a callback for leaving this plugin query context.
        """
        ...

    async def on_drag_out(self, ctx: Context, option: DragOutListenOption) -> DragOutListenResult:
        """
        Register a notification after a result file drag reaches a terminal status.

        Setting ResultDragData is what makes a result draggable. This callback
        cannot block or cancel that drag. Remove the plugin's own source files
        only when the event status is ``success``.
        """
        ...

    async def register_query_commands(self, ctx: Context, commands: List[MetadataCommand]) -> None:
        """
        Deprecated: Declare static ``Commands`` in ``plugin.json`` instead.

        Replace the plugin's runtime query commands.

        Invalid debounce values leave the previous commands intact. Metadata
        commands take precedence over runtime commands with the same name.

        Commands provide structured sub-commands for your plugin.
        For example, ">todo add" and ">todo list" both use the
        "todo" trigger keyword but have different commands.

        Args:
            ctx: Context
            commands: List of commands to register

        Example:
            await api.register_query_commands(ctx, [
                MetadataCommand(
                    command="add",
                    description="Add a new todo"
                ),
                MetadataCommand(
                    command="list",
                    description="List all todos"
                ),
            ])
        """
        ...

    async def get_trigger_keywords(self, ctx: Context, option: GetTriggerKeywordsOption) -> GetTriggerKeywordsResult:
        """Return this plugin's effective triggers, including '*'; skip it when building a prefixed query."""
        ...

    async def get_plugin_info(self, ctx: Context, option: GetPluginInfoOption) -> GetPluginInfoResult:
        """Look up a local plugin by ID without starting its runtime."""
        ...

    async def acquire_keep_alive(self, ctx: Context, option: AcquireKeepAliveOption) -> AcquireKeepAliveResult: ...

    async def release_keep_alive(self, ctx: Context, option: ReleaseKeepAliveOption) -> ReleaseKeepAliveResult: ...

    async def register_trigger_keyword(self, ctx: Context, option: RegisterTriggerKeywordOption) -> RegisterTriggerKeywordResult:
        """Register or update this plugin's trigger; invalid or occupied keywords fail."""
        ...

    async def unregister_trigger_keyword(self, ctx: Context, option: UnregisterTriggerKeywordOption) -> UnregisterTriggerKeywordResult:
        """Release this plugin's runtime trigger and hint; repeating the operation succeeds."""
        ...

    async def register_result_action(self, ctx: Context, option: RegisterResultActionOption) -> RegisterResultActionResult:
        """Deprecated: Declare static ``ResultActions`` in ``plugin.json`` instead. Offer an action on matching results from other plugins."""
        ...

    async def unregister_result_action(self, ctx: Context, option: UnregisterResultActionOption) -> UnregisterResultActionResult:
        """Deprecated: Declare static ``ResultActions`` in ``plugin.json`` instead. Remove a previously offered action by id."""
        ...

    async def register_plugin_tool(self, ctx: Context, option: RegisterPluginToolOption) -> RegisterPluginToolResult:
        """Deprecated: Declare static ``PluginTools`` in ``plugin.json`` instead. Register a plugin tool. Requires Wox >= 2.4.5."""
        ...

    async def unregister_plugin_tool(self, ctx: Context, option: UnregisterPluginToolOption) -> UnregisterPluginToolResult:
        """Deprecated: Declare static ``PluginTools`` in ``plugin.json`` instead. Unregister this plugin's tool; repeating the operation succeeds. Requires Wox >= 2.4.5."""
        ...

    async def list_plugin_tools(self, ctx: Context, option: ListPluginToolsOption) -> ListPluginToolsResult:
        """List callable tools from initialized, enabled plugins. Requires Wox >= 2.4.5."""
        ...

    async def invoke_plugin_tool(self, ctx: Context, option: InvokePluginToolOption) -> InvokePluginToolResult:
        """Invoke another plugin's tool after schema validation. Requires Wox >= 2.4.5."""
        ...

    async def ai_chat_stream(
        self,
        ctx: Context,
        model: AIModel,
        conversations: List[Conversation],
        callback: ChatStreamCallback,
        options: Optional[ChatOptions] = None,
    ) -> None:
        """
        Start an AI chat stream.

        Sends a conversation history to an AI model and receives
        streaming responses via the callback. The model is required.
        Requires the plugin ``ai`` feature.

        Args:
            ctx: Context
            model: AI model to use (provider and name)
            conversations: Conversation history
            callback: Stream callback function.
                     Receives ChatStreamData with status and content.
                     Start failures arrive as status ``error``.
            options: Optional thinking mode and loop policy. Omit for a normal chat.

        Example:
            def on_stream_data(stream_data: ChatStreamData):
                if stream_data.status == ChatStreamDataType.STREAMING:
                    update_display(stream_data.data)
                elif stream_data.status == ChatStreamDataType.FINISHED:
                    finalize(stream_data.data)

            await api.ai_chat_stream(
                ctx,
                model=AIModel(name="gpt-4", provider="openai"),
                conversations=[
                    Conversation.new_user_message("Hello!"),
                ],
                callback=on_stream_data
            )
        """
        ...

    async def on_mru_restore(
        self,
        ctx: Context,
        callback: Callable[[Context, MRUData], Optional[Result] | Awaitable[Optional[Result]]],
    ) -> None:
        """
        Register MRU (Most Recently Used) restore callback.

        Deprecated: Set ``Result.restore`` on restorable results and implement
        ``async def restore_query_result(self, ctx, request)`` on your plugin class
        instead of registering during ``init()``.

        The callback reconstructs a result from its stored MRU data. The plugin
        must declare the MRU feature. Return a Result, or None if the item is
        no longer valid. Return promptly; start-page restoration has a timeout.

        Args:
            ctx: Context
            callback: Function that restores MRU item
                    Receives: MRUData
                    Returns: Result or None

        Example:
            async def _on_mru_restore(ctx: Context, mru: MRUData):
                path = mru.context_data.get("path")
                if path and os.path.exists(path):
                    return Result(
                        title=os.path.basename(path),
                        sub_title=path,
                        icon=WoxImage.new_absolute(path)
                    )
                return None  # Item cannot be restored

            await api.on_mru_restore(ctx, self._on_mru_restore)
        """
        ...

    async def get_updatable_result(self, ctx: Context, result_id: str) -> Optional[UpdatableResult]:
        """
        Get a snapshot of a result from the result cache.

        Returns an UpdatableResult with cached values, or None if the result
        is not found. A cached result is not necessarily still visible.

        System actions and tails (like favorite icon) are filtered
        out and re-added automatically by update_result().

        Args:
            ctx: Context
            result_id: ID of the result to get

        Returns:
            Optional[UpdatableResult]: Current state or None

        Example:
            # In an action handler
            updatable_result = await api.get_updatable_result(ctx, result_id)
            if updatable_result is None:
                return  # Result not found in cache

            # Modify fields
            updatable_result.title = "Updated title"
            updatable_result.tails.append(ResultTail(...))

            # Apply updates
            await api.update_result(ctx, updatable_result)
        """
        ...

    async def update_result(self, ctx: Context, result: UpdatableResult) -> bool:
        """
        Update a query result displayed in the UI.

        Returns True if the UI accepted the update. Returns False if it was
        rejected, including when the result is no longer available. Unset
        fields are left unchanged; stop periodic updates after a rejection.

        This is designed for long-running operations in Action handlers.
        Set prevent_hide_after_action=True in your action to keep
        Wox visible during updates.

        Args:
            ctx: Context
            result: UpdatableResult with id (required) and optional fields

        Returns:
            bool: True if accepted, False if rejected

        Example:
            async def my_action(action_ctx: ActionContext):
                # Update title
                await api.update_result(ctx, UpdatableResult(
                    id=action_ctx.result_id,
                    title="Downloading... 50%"
                ))

                # Update multiple fields
                await api.update_result(ctx, UpdatableResult(
                    id=action_ctx.result_id,
                    title="Processing...",
                    tails=[ResultTail(...)]
                ))
        """
        ...

    async def update_plugin_preview(self, ctx: Context, option: UpdatePluginPreviewOption) -> UpdatePluginPreviewResult:
        """Update the current session's existing WoxView plugin preview."""
        ...

    async def update_plugin_preview_data(self, ctx: Context, option: UpdatePluginPreviewDataOption) -> UpdatePluginPreviewDataResult:
        """Replace the supplied data fields of a uniquely keyed chart in the visible plugin preview."""
        ...

    async def remove_result(self, ctx: Context, option: RemoveResultOption) -> RemoveResultResult:
        """Remove a result owned by this plugin, using its original query context.

        If the requested selection is unavailable, the current selection or nearest row is used.
        """
        ...

    async def push_results(self, ctx: Context, query: Query, results: List[Result]) -> bool:
        """
        Push additional results for the current query.

        The query must include its ID and session ID. Returns True if the UI
        accepted the results, or False if the update was rejected.

        Useful for:
        - Streaming results as they become available
        - Showing partial results before full completion
        - Adding results from long-running operations

        Args:
            ctx: Context
            query: Current query (must match the active query)
            results: Results to append to the list

        Returns:
            bool: True if accepted, False if rejected

        Example:
            async def query_with_streaming(ctx: Context, query: Query) -> QueryResponse:
                # QueryResponse requires Wox >= 2.0.4. Return List[Result]
                # instead when supporting older Wox releases.
                # Return initial results immediately
                initial_results = await get_quick_results(query)
                asyncio.create_task(fetch_more_results(ctx, query))
                return QueryResponse(results=initial_results)

            async def fetch_more_results(ctx: Context, query: Query):
                # Fetch and push results as they arrive
                for batch in await fetch_in_batches(query):
                    await api.push_results(ctx, query, batch)
        """
        ...

    async def refresh_query(self, ctx: Context, param: RefreshQueryParam) -> None:
        """
        Re-execute the current query with existing text.

        Useful when plugin data changes and you want to update
        results without user retyping.

        Args:
            ctx: Context
            param: RefreshQueryParam controlling selection behavior

        Example:
            # After marking as favorite - keep selection
            await api.refresh_query(ctx, RefreshQueryParam(
                preserve_selected_index=True
            ))

            # After deleting item - reset to first
            await api.refresh_query(ctx, RefreshQueryParam(
                preserve_selected_index=False
            ))

            # After moving an item, follow that result
            await api.refresh_query(ctx, RefreshQueryParam(
                selected_result_id=item_id
            ))
        """
        ...

    async def copy(self, ctx: Context, params: CopyParams) -> None:
        """
        Copy text or image to system clipboard.

        Args:
            ctx: Context
            params: CopyParams with content type and data

        Example:
            # Copy text
            await api.copy(ctx, CopyParams(
                type=CopyType.TEXT,
                text="Hello, World!"
            ))

            # Copy image
            await api.copy(ctx, CopyParams(
                type=CopyType.IMAGE,
                wox_image=WoxImage.new_absolute("/path/to/image.png").to_dict()
            ))
        """
        ...

    async def paste(self, ctx: Context, option: PasteOption) -> PasteResult:
        """Paste into the last active window recorded by Wox."""
        ...

    async def screenshot(self, ctx: Context, option: ScreenshotOption) -> ScreenshotResult:
        """
        Start the built-in screenshot workflow.

        Args:
            ctx: Context
            option: Screenshot options

        Returns:
            ScreenshotResult: success state, saved image path, and error message
        """
        ...

    async def get_cache_folder(self, ctx: Context) -> str:
        """
        Get this plugin's dedicated cache directory.

        The folder is ``~/.wox/cache/plugins/<plugin-id>/``. Wox creates it if
        needed and deletes it when the plugin is uninstalled. Use it for
        machine-local files such as downloads and search caches. Persist user
        preferences with ``get_setting`` / ``set_setting`` instead.

        Args:
            ctx: Context

        Returns:
            str: Absolute cache directory path, or empty string on failure

        Example:
            cache_dir = await api.get_cache_folder(ctx)
            if not cache_dir:
                raise RuntimeError("Plugin cache folder is unavailable")
            gif_path = os.path.join(cache_dir, "downloads", "item.gif")
        """
        ...

    async def get_theme_colors(self, ctx: Context, option: Optional[GetThemeColorsOption] = None) -> GetThemeColorsResult:
        """
        Current launcher palette as opaque ``#RRGGBB`` colors.

        Use this for HTML/webview previews so plugin surfaces follow the
        active light or dark Wox theme. Requires Wox >= 2.4.5.
        """
        ...

    async def get_os_permission_status(self, ctx: Context, option: OSPermissionOption) -> OSPermissionResult:
        """Check Wox's OS permission without prompting."""
        ...

    async def request_os_permission(self, ctx: Context, option: OSPermissionOption) -> OSPermissionResult:
        """Request Wox's OS permission in response to an explicit user action."""
        ...

    async def read_file(self, ctx: Context, option: ReadFileOption) -> ReadFileResult:
        """Read a bounded file chunk inside an authorized directory."""
        ...

    async def start_http_request(self, ctx: Context, option: StartHttpRequestOption) -> StartHttpRequestResult:
        """Start an asynchronous streaming HTTP request executed by Core."""
        ...

    async def cancel_http_request(self, ctx: Context, option: CancelHttpRequestOption) -> CancelHttpRequestResult:
        """Cancel a running asynchronous HTTP request owned by this plugin."""
        ...

    async def get_http_request_status(self, ctx: Context, option: GetHttpRequestStatusOption) -> GetHttpRequestStatusResult:
        """Inspect the current or recent status of an asynchronous HTTP request."""
        ...

    async def get_clipboard_revision(self, ctx: Context, option: Optional[GetClipboardRevisionOption] = None) -> GetClipboardRevisionResult:
        """Return an opaque monotonic clipboard revision token."""
        ...

    async def copy_if_unchanged(self, ctx: Context, option: CopyIfUnchangedOption) -> CopyIfUnchangedResult:
        """Write text or an image only if the clipboard still matches expected_revision."""
        ...

    async def speak_text(self, ctx: Context, option: SpeakTextOption) -> SpeakTextResult:
        """Synthesize text using the operating system's native TTS engine."""
        ...

    async def stop_speech(self, ctx: Context, option: Optional[StopSpeechOption] = None) -> StopSpeechResult:
        """Stop an active speech task owned by this plugin."""
        ...

    async def list_speech_voices(self, ctx: Context, option: Optional[ListSpeechVoicesOption] = None) -> ListSpeechVoicesResult:
        """Enumerate installed system TTS voices."""
        ...

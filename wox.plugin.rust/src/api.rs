use crate::abi::call_wox_api;
use crate::callback;
use crate::types::{
    ChatOptions, ChatStreamData, Conversation, DragOutEvent, DragOutListenResult, GetPluginInfoOption,
    GetPluginInfoResult, InvokePluginToolOption, InvokePluginToolResult, ListPluginToolsOption,
    ListPluginToolsResult, Model, OsPermissionOption, OsPermissionResult, RemoveResultOption,
    RemoveResultResult, ScreenshotOption, ScreenshotResult,
    AcquireKeepAliveOption, AcquireKeepAliveResult, ActionContext, CancelDownloadOption,
    CancelDownloadResult, ClearAlarmOption, ClearAlarmResult, ClearAllAlarmsOption,
    ClearAllAlarmsResult, CloseArchiveOption, CloseArchiveResult, ControlAudioOption,
    ControlAudioResult, CopyFileToDataOption, CopyFileToDataResult, CopyParams, CreateAlarmOption,
    CreateDirOption, CreateDirResult,
    EnsureDataFileOption, EnsureDataFileResult, OpenDataFileOption, OpenDataFileResult,
    SyncDataFileOption, SyncDataFileResult,
    CreateAlarmResult, CreateWindowOption, CreateWindowResult, DataFileEntry, DbDeleteOption,
    DbDeleteResult, DbExecOption, DbExecResult, DbQueryOption, DbQueryResult, DbRenameOption,
    DbRenameResult, DeleteCacheOption, DeleteCacheResult, DeleteDataFileOption,
    DeleteDataFileResult, DeleteDownloadCacheOption, DeleteDownloadCacheResult, DeletePathOption, DeletePathResult, DownloadStatus,
    FormActionContext, GetAlarmOption, GetAlarmResult, GetAudioStateOption, GetAudioStateResult,
    GetDownloadStatusOption, GetDownloadStatusResult, GetThemeColorsResult,
    GetTriggerKeywordsOption, GetTriggerKeywordsResult,
    RegisterTriggerKeywordOption, RegisterTriggerKeywordResult,
    UnregisterTriggerKeywordOption, UnregisterTriggerKeywordResult,
    OnHotkeyOption, OnHotkeyResult, HttpFetchBatchOption,
    FilesystemAccessMode, FilesystemErrorCode, FilesystemPermissionRequestOption, FilesystemPermissionRequestResult, ListFilesystemPermissionsOption, ListFilesystemPermissionsResult,
    RevokeFilesystemPermissionOption, RevokeFilesystemPermissionResult,
    HttpFetchBatchResult, HttpFetchOption, HttpFetchResult, ListAlarmsOption, ListAlarmsResult,
    ListDataFilesOption, ListDataFilesResult, ListDirOption, ListDirResult,
    ListNetworkPermissionsOption, ListNetworkPermissionsResult, ListQueryHotkeysOption,
    ListQueryHotkeysResult, ListSettingsOption,
    ListSettingsResult, LogLevel, MRUData, MatchStringsOption, MatchStringsResult,
    MovePathOption, MovePathResult,
    NetworkPermissionRequestOption, NetworkPermissionRequestResult, OpenArchiveOption,
    OpenArchiveResult, OpenFolderOption, OpenFolderResult, OpenUrlOption, OpenUrlResult,
    PasteOption, PasteResult, PlainQuery, PlayAudioOption, PlayAudioResult, PluginToolDescriptor, PluginToolError,
    ConfirmOption, ConfirmResult,
    PromptQueryHotkeyOption, PromptQueryHotkeyResult,
    MarkAttentionReadOption, MarkAttentionReadResult,
    PushAttentionRequest, QueryResult, QueryResultAction, ReadCacheOption, ReadCacheResult,
    ReadDataFileOption,
    ReadDataFileResult, ReadFileOption, ReadFileResult, ReadNextArchiveEntryOption,
    ReadNextArchiveEntryResult, RefreshQueryParam, RegisterPluginToolResult,
    RegisterResultActionResult, ReleaseKeepAliveOption, ReleaseKeepAliveResult,
    ResultActionDescriptor, RevokeNetworkPermissionOption, RevokeNetworkPermissionResult,
    SetSettingOption, SetSettingResult, SetSettingsOption, SetSettingsResult, ShowToastMsgOption,
    ShowToastMsgResult, StartDownloadOption, StartDownloadResult, StatPathOption, StatPathResult,
    ToolbarMsg, UnregisterPluginToolOption, UnregisterPluginToolResult,
    UnregisterResultActionOption, UnregisterResultActionResult, UpdatableResult,
    UpdatePluginPreviewDataOption, UpdatePluginPreviewDataResult, UpdatePluginPreviewOption,
    UpdatePluginPreviewResult, WindowCloseOption,
    WindowContentCommandOption, WindowContentSetOption, WindowContentUpdateOption, WindowEvent,
    WindowGetBoundsOption, WindowGetBoundsResult, WindowHideOption, WindowResult,
    WindowSaveFileOption, WindowSaveFileResult, WindowSetOptionsOption, WindowShowOption,
    WoxPreview, WoxViewPreviewEvent, WriteCacheOption, WriteCacheResult, WriteDataFileOption,
    WriteFileOption, WriteFileResult,
    WriteDataFileResult,
};
use serde::de::DeserializeOwned;
use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Default)]
pub struct Context {
    pub session_id: String,
    pub query_id: String,
}

impl Context {
    pub fn new(session_id: impl Into<String>, query_id: impl Into<String>) -> Self {
        Self {
            session_id: session_id.into(),
            query_id: query_id.into(),
        }
    }

    /// Reports whether Wox canceled the currently executing query. Poll between bounded
    /// batches of CPU work and return early when true. Uses the host's advertised query
    /// cancel probe on `wox_api`, and safely returns `false` outside a query or on older hosts.
    pub fn is_canceled(&self) -> bool {
        crate::abi::query_is_canceled()
    }
}

#[derive(Debug, Default, Clone, Copy)]
pub struct WoxApi;

impl WoxApi {
    /// Returns a snapshot while this plugin still owns the cached row.
    pub fn get_updatable_result(&self, _ctx: &Context, result_id: &str) -> Option<UpdatableResult> {
        self.invoke(
            "GetUpdatableResult",
            &serde_json::json!({"resultId": result_id}),
        )
        .unwrap_or_default()
    }

    /// Removes a visible row and optionally selects a replacement.
    pub fn remove_result(&self, _ctx: &Context, option: RemoveResultOption) -> RemoveResultResult {
        self.invoke("RemoveResult", &option).unwrap_or_default()
    }

    /// Subscribe once during init to receive completed and canceled file drags.
    pub fn on_drag_out<F>(&self, _ctx: &Context, handler: F) -> DragOutListenResult
    where
        F: Fn(&Context, &WoxApi, DragOutEvent) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("drag");
        let result = self
            .invoke::<_, DragOutListenResult>("OnDragOut", &serde_json::json!({"CallbackId": id}))
            .unwrap_or_default();
        if result.success {
            callback::register_drag_out(id, Box::new(handler));
        }
        result
    }

    /// Requests interactive capture with the screenshot capability.
    pub fn screenshot(&self, _ctx: &Context, option: ScreenshotOption) -> ScreenshotResult {
        self.invoke("Screenshot", &option)
            .unwrap_or_else(|err_msg| ScreenshotResult {
                err_msg,
                ..Default::default()
            })
    }

    /// Checks a system permission without prompting.
    pub fn get_os_permission_status(
        &self,
        _ctx: &Context,
        option: OsPermissionOption,
    ) -> OsPermissionResult {
        self.invoke("GetOSPermissionStatus", &option)
            .unwrap_or_default()
    }

    /// Requests a system permission with an optional user-facing reason.
    pub fn request_os_permission(
        &self,
        _ctx: &Context,
        option: OsPermissionOption,
    ) -> OsPermissionResult {
        self.invoke("RequestOSPermission", &option)
            .unwrap_or_default()
    }

    /// Checks installation, enablement and runtime readiness separately.
    pub fn get_plugin_info(
        &self,
        _ctx: &Context,
        option: GetPluginInfoOption,
    ) -> GetPluginInfoResult {
        self.invoke("GetPluginInfo", &option)
            .unwrap_or_else(|err_msg| GetPluginInfoResult {
                err_msg,
                ..Default::default()
            })
    }

    /// Lists available tools, optionally filtered by owner. Requires plugin_tools.
    pub fn list_plugin_tools(
        &self,
        _ctx: &Context,
        option: ListPluginToolsOption,
    ) -> ListPluginToolsResult {
        self.invoke("ListPluginTools", &option)
            .unwrap_or_else(|message| ListPluginToolsResult {
                error: Some(PluginToolError {
                    code: "HOST_ERROR".into(),
                    message,
                }),
                ..Default::default()
            })
    }

    /// Invokes a tool with JSON arguments. Check the structured error before reading output.
    pub fn invoke_plugin_tool(
        &self,
        _ctx: &Context,
        option: InvokePluginToolOption,
    ) -> InvokePluginToolResult {
        self.invoke("InvokePluginTool", &option)
            .unwrap_or_else(|message| InvokePluginToolResult::err("HOST_ERROR", message))
    }

    /// Refreshes selected Glances. An empty slice includes every selected ID for this plugin.
    pub fn refresh_glance(&self, _ctx: &Context, ids: &[String]) -> Result<(), String> {
        self.invoke::<_, String>("RefreshGlance", &serde_json::json!({"Ids": ids}))
            .map(drop)
    }

    /// Setup errors return immediately. Stream events contain cumulative text.
    pub fn ai_chat_stream<F>(
        &self,
        _ctx: &Context,
        model: Model,
        conversations: Vec<Conversation>,
        options: ChatOptions,
        handler: F,
    ) -> Result<(), String>
    where
        F: Fn(&Context, &WoxApi, ChatStreamData) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("chat");
        self.invoke::<_, String>(
            "AIChatStream",
            &serde_json::json!({
                "CallbackId": id,
                "Model": model,
                "Conversations": conversations,
                "Options": options,
            }),
        )?;
        // The host serializes guest entries, so events cannot arrive before this call returns.
        callback::register_chat_stream(id, Box::new(handler));
        Ok(())
    }

    fn invoke<P: Serialize, R: DeserializeOwned + Default>(
        &self,
        method: &str,
        params: &P,
    ) -> Result<R, String> {
        call_wox_api(method, params)
    }

    pub fn log(&self, _ctx: &Context, level: LogLevel, msg: impl Into<String>) {
        #[derive(Serialize)]
        struct Params {
            level: LogLevel,
            msg: String,
        }
        let _: Result<String, _> = self.invoke(
            "Log",
            &Params {
                level,
                msg: msg.into(),
            },
        );
    }

    pub fn get_translation(&self, _ctx: &Context, key: impl Into<String>) -> String {
        #[derive(Serialize)]
        struct Params {
            key: String,
        }
        self.invoke("GetTranslation", &Params { key: key.into() })
            .unwrap_or_default()
    }

    pub fn get_setting(&self, _ctx: &Context, key: impl Into<String>) -> String {
        #[derive(Serialize)]
        struct Params {
            key: String,
        }
        self.invoke("GetSetting", &Params { key: key.into() })
            .unwrap_or_default()
    }

    pub fn set_setting(&self, _ctx: &Context, option: SetSettingOption) -> SetSettingResult {
        self.invoke("SetSetting", &option).unwrap_or_else(|e| SetSettingResult {
            success: false,
            err_msg: e,
        })
    }

    /// Cache entries are machine-local: not cloud-synced and may be deleted at any time.
    /// Store configuration and preferences with `get_setting` / `set_setting` instead.
    pub fn read_cache(&self, _ctx: &Context, option: ReadCacheOption) -> ReadCacheResult {
        self.invoke("ReadCache", &option)
            .unwrap_or_else(|e| ReadCacheResult {
                success: false,
                found: false,
                data: String::new(),
                err_msg: e,
            })
    }

    pub fn write_cache(&self, _ctx: &Context, option: WriteCacheOption) -> WriteCacheResult {
        self.invoke("WriteCache", &option)
            .unwrap_or_else(|e| WriteCacheResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn delete_cache(&self, _ctx: &Context, option: DeleteCacheOption) -> DeleteCacheResult {
        self.invoke("DeleteCache", &option)
            .unwrap_or_else(|e| DeleteCacheResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn create_alarm(&self, _ctx: &Context, option: CreateAlarmOption) -> CreateAlarmResult {
        self.invoke("CreateAlarm", &option)
            .unwrap_or_else(|e| CreateAlarmResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn clear_alarm(&self, _ctx: &Context, option: ClearAlarmOption) -> ClearAlarmResult {
        self.invoke("ClearAlarm", &option)
            .unwrap_or_else(|e| ClearAlarmResult {
                success: false,
                cleared: false,
                err_msg: e,
            })
    }

    pub fn clear_all_alarms(&self, _ctx: &Context) -> ClearAllAlarmsResult {
        self.invoke("ClearAllAlarms", &ClearAllAlarmsOption {})
            .unwrap_or_else(|e| ClearAllAlarmsResult {
                success: false,
                cleared: 0,
                err_msg: e,
            })
    }

    pub fn get_alarm(&self, _ctx: &Context, option: GetAlarmOption) -> GetAlarmResult {
        self.invoke("GetAlarm", &option)
            .unwrap_or_else(|e| GetAlarmResult {
                success: false,
                found: false,
                alarm: None,
                err_msg: e,
            })
    }

    pub fn list_alarms(&self, _ctx: &Context) -> ListAlarmsResult {
        self.invoke("ListAlarms", &ListAlarmsOption {})
            .unwrap_or_else(|e| ListAlarmsResult {
                success: false,
                alarms: Vec::new(),
                err_msg: e,
            })
    }

    pub fn play_audio_effect(&self, ctx: &Context, path: impl Into<String>) -> PlayAudioResult {
        self.play_audio(ctx, PlayAudioOption::effect(path), None)
    }

    pub fn play_audio(
        &self,
        _ctx: &Context,
        option: PlayAudioOption,
        on_event: Option<callback::AudioEventHandler>,
    ) -> PlayAudioResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct PlayAudioRequest {
            #[serde(flatten)]
            option: PlayAudioOption,
            #[serde(skip_serializing_if = "String::is_empty")]
            callback_id: String,
        }

        let callback_id = if let Some(handler) = on_event {
            let id = callback::next_callback_id("audio");
            callback::register_audio_event(id.clone(), handler);
            id
        } else {
            String::new()
        };
        let req = PlayAudioRequest {
            option,
            callback_id: callback_id.clone(),
        };
        match self.invoke::<_, PlayAudioResult>("PlayAudio", &req) {
            Ok(res) => {
                if !res.success && !callback_id.is_empty() {
                    callback::release_audio_event(&callback_id);
                }
                res
            }
            Err(e) => {
                if !callback_id.is_empty() {
                    callback::release_audio_event(&callback_id);
                }
                PlayAudioResult {
                    success: false,
                    session_id: String::new(),
                    err_msg: e,
                }
            }
        }
    }

    pub fn control_audio(&self, _ctx: &Context, option: ControlAudioOption) -> ControlAudioResult {
        self.invoke("ControlAudio", &option)
            .unwrap_or_else(|e| ControlAudioResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn get_audio_state(
        &self,
        _ctx: &Context,
        option: GetAudioStateOption,
    ) -> GetAudioStateResult {
        self.invoke("GetAudioState", &option)
            .unwrap_or_else(|e| GetAudioStateResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn speak_text(
        &self,
        _ctx: &Context,
        option: crate::types::SpeakTextOption,
        on_event: Option<callback::SpeechEventHandler>,
    ) -> crate::types::SpeakTextResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct SpeakTextWire {
            #[serde(flatten)]
            option: crate::types::SpeakTextOption,
            #[serde(rename = "CallbackID", skip_serializing_if = "String::is_empty")]
            callback_id: String,
        }
        let callback_id = if let Some(handler) = on_event {
            let id = callback::next_callback_id("speech");
            callback::register_speech_event(id.clone(), handler);
            id
        } else {
            String::new()
        };
        let req = SpeakTextWire {
            option,
            callback_id: callback_id.clone(),
        };
        match self.invoke::<_, crate::types::SpeakTextResult>("SpeakText", &req) {
            Ok(res) => {
                if !res.success && !callback_id.is_empty() {
                    callback::release_speech_event(&callback_id);
                }
                res
            }
            Err(e) => {
                if !callback_id.is_empty() {
                    callback::release_speech_event(&callback_id);
                }
                crate::types::SpeakTextResult {
                    success: false,
                    task_id: String::new(),
                    err_msg: e,
                }
            }
        }
    }

    pub fn stop_speech(
        &self,
        _ctx: &Context,
        option: crate::types::StopSpeechOption,
    ) -> crate::types::StopSpeechResult {
        self.invoke("StopSpeech", &option)
            .unwrap_or_else(|e| crate::types::StopSpeechResult {
                success: false,
                stopped: false,
                err_msg: e,
            })
    }

    pub fn list_speech_voices(
        &self,
        _ctx: &Context,
        option: crate::types::ListSpeechVoicesOption,
    ) -> crate::types::ListSpeechVoicesResult {
        self.invoke("ListSpeechVoices", &option)
            .unwrap_or_else(|e| crate::types::ListSpeechVoicesResult {
                success: false,
                supported: false,
                voices: Vec::new(),
                err_msg: e,
            })
    }

    pub fn acquire_keep_alive(
        &self,
        _ctx: &Context,
        option: AcquireKeepAliveOption,
    ) -> AcquireKeepAliveResult {
        self.invoke("AcquireKeepAlive", &option)
            .unwrap_or_else(|e| AcquireKeepAliveResult {
                success: false,
                lease_id: String::new(),
                err_msg: e,
            })
    }

    pub fn release_keep_alive(
        &self,
        _ctx: &Context,
        option: ReleaseKeepAliveOption,
    ) -> ReleaseKeepAliveResult {
        self.invoke("ReleaseKeepAlive", &option)
            .unwrap_or_else(|e| ReleaseKeepAliveResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn create_window<F>(
        &self,
        _ctx: &Context,
        option: CreateWindowOption,
        on_event: F,
    ) -> CreateWindowResult
    where
        F: Fn(&Context, &WoxApi, WindowEvent) + Send + Sync + 'static,
    {
        #[derive(Serialize)]
        struct CreateWindowRequest {
            #[serde(rename = "Content")]
            content: crate::types::WindowContent,
            #[serde(rename = "Window")]
            window: crate::types::WindowOptions,
            #[serde(rename = "CallbackID")]
            callback_id: String,
        }

        let callback_id = callback::next_callback_id("win");
        callback::register_window_event(callback_id.clone(), Box::new(on_event));

        let res: Result<CreateWindowResult, String> = self.invoke(
            "CreateWindow",
            &CreateWindowRequest {
                content: option.content,
                window: option.window,
                callback_id: callback_id.clone(),
            },
        );
        match res {
            Ok(out) => {
                if !out.success {
                    callback::release_window_event(&callback_id);
                }
                out
            }
            Err(e) => {
                callback::release_window_event(&callback_id);
                CreateWindowResult {
                    success: false,
                    err_msg: e,
                    window_id: String::new(),
                }
            }
        }
    }

    fn window_op<O: Serialize>(
        &self,
        method: &str,
        window_id: &str,
        option: &O,
    ) -> WindowResult {
        #[derive(Serialize)]
        struct WindowOpRequest<'a, O: Serialize> {
            #[serde(rename = "windowID")]
            window_id: &'a str,
            option: &'a O,
        }
        self.invoke(method, &WindowOpRequest { window_id, option })
            .unwrap_or_else(|e| WindowResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn window_show(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowShowOption,
    ) -> WindowResult {
        self.window_op("WindowShow", window_id, &option)
    }

    pub fn window_hide(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowHideOption,
    ) -> WindowResult {
        self.window_op("WindowHide", window_id, &option)
    }

    pub fn window_close(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowCloseOption,
    ) -> WindowResult {
        self.window_op("WindowClose", window_id, &option)
    }

    pub fn window_set_options(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowSetOptionsOption,
    ) -> WindowResult {
        self.window_op("WindowSetOptions", window_id, &option)
    }

    pub fn window_content_set(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowContentSetOption,
    ) -> WindowResult {
        self.window_op("WindowContentSet", window_id, &option)
    }

    pub fn window_content_update(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowContentUpdateOption,
    ) -> WindowResult {
        self.window_op("WindowContentUpdate", window_id, &option)
    }

    pub fn window_content_command(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowContentCommandOption,
    ) -> WindowResult {
        self.window_op("WindowContentCommand", window_id, &option)
    }

    pub fn window_get_bounds(&self, _ctx: &Context, window_id: &str) -> WindowGetBoundsResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct WindowBoundsRequest<'a> {
            window_id: &'a str,
            option: WindowGetBoundsOption,
        }
        let req = WindowBoundsRequest {
            window_id,
            option: WindowGetBoundsOption {},
        };
        self.invoke("WindowGetBounds", &req)
            .unwrap_or_else(|e| WindowGetBoundsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn window_save_file(
        &self,
        _ctx: &Context,
        window_id: &str,
        option: WindowSaveFileOption,
    ) -> WindowSaveFileResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct WindowSaveFileRequest<'a> {
            window_id: &'a str,
            option: WindowSaveFileOption,
        }
        let req = WindowSaveFileRequest { window_id, option };
        self.invoke("WindowSaveFile", &req)
            .unwrap_or_else(|e| WindowSaveFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn http_fetch(&self, _ctx: &Context, option: HttpFetchOption) -> HttpFetchResult {
        self.invoke("HttpFetch", &option).unwrap_or_else(|e| HttpFetchResult {
            success: false,
            err_msg: e,
            ..Default::default()
        })
    }

    pub fn http_fetch_batch(
        &self,
        _ctx: &Context,
        option: HttpFetchBatchOption,
    ) -> HttpFetchBatchResult {
        self.invoke("HttpFetchBatch", &option)
            .unwrap_or_else(|e| HttpFetchBatchResult {
                success: false,
                err_msg: e,
                results: Vec::new(),
            })
    }

    pub fn start_http_request(
        &self,
        _ctx: &Context,
        option: crate::types::StartHttpRequestOption,
        on_event: Option<callback::HttpRequestEventHandler>,
    ) -> crate::types::StartHttpRequestResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct StartHttpRequestWire {
            #[serde(flatten)]
            option: crate::types::StartHttpRequestOption,
            #[serde(rename = "CallbackID", skip_serializing_if = "String::is_empty")]
            callback_id: String,
        }
        let callback_id = if let Some(handler) = on_event {
            let id = callback::next_callback_id("http");
            callback::register_http_request_event(id.clone(), handler);
            id
        } else {
            String::new()
        };
        let req = StartHttpRequestWire {
            option,
            callback_id: callback_id.clone(),
        };
        match self.invoke::<_, crate::types::StartHttpRequestResult>("StartHttpRequest", &req) {
            Ok(res) => {
                if (!res.success || res.already_running) && !callback_id.is_empty() {
                    callback::release_http_request_event(&callback_id);
                }
                res
            }
            Err(e) => {
                if !callback_id.is_empty() {
                    callback::release_http_request_event(&callback_id);
                }
                crate::types::StartHttpRequestResult {
                    success: false,
                    err_msg: e,
                    ..Default::default()
                }
            }
        }
    }

    pub fn cancel_http_request(
        &self,
        _ctx: &Context,
        option: crate::types::CancelHttpRequestOption,
    ) -> crate::types::CancelHttpRequestResult {
        self.invoke("CancelHttpRequest", &option)
            .unwrap_or_else(|e| crate::types::CancelHttpRequestResult {
                success: false,
                canceled: false,
                err_msg: e,
            })
    }

    pub fn get_http_request_status(
        &self,
        _ctx: &Context,
        option: crate::types::GetHttpRequestStatusOption,
    ) -> crate::types::GetHttpRequestStatusResult {
        self.invoke("GetHttpRequestStatus", &option)
            .unwrap_or_else(|e| crate::types::GetHttpRequestStatusResult {
                success: false,
                found: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn request_network_permission(
        &self,
        _ctx: &Context,
        option: NetworkPermissionRequestOption,
    ) -> NetworkPermissionRequestResult {
        self.invoke("RequestNetworkPermission", &option)
            .unwrap_or_else(|e| NetworkPermissionRequestResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn list_network_permissions(
        &self,
        _ctx: &Context,
        option: ListNetworkPermissionsOption,
    ) -> ListNetworkPermissionsResult {
        self.invoke("ListNetworkPermissions", &option)
            .unwrap_or_else(|e| ListNetworkPermissionsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn revoke_network_permission(
        &self,
        _ctx: &Context,
        option: RevokeNetworkPermissionOption,
    ) -> RevokeNetworkPermissionResult {
        self.invoke("RevokeNetworkPermission", &option)
            .unwrap_or_else(|e| RevokeNetworkPermissionResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn copy(&self, _ctx: &Context, params: CopyParams) {
        let _: Result<String, _> = self.invoke("Copy", &params);
    }

    pub fn get_clipboard_revision(
        &self,
        _ctx: &Context,
        option: crate::types::GetClipboardRevisionOption,
    ) -> crate::types::GetClipboardRevisionResult {
        self.invoke("GetClipboardRevision", &option)
            .unwrap_or_else(|e| crate::types::GetClipboardRevisionResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn copy_if_unchanged(
        &self,
        _ctx: &Context,
        option: crate::types::CopyIfUnchangedOption,
    ) -> crate::types::CopyIfUnchangedResult {
        self.invoke("CopyIfUnchanged", &option)
            .unwrap_or_else(|e| crate::types::CopyIfUnchangedResult {
                success: false,
                written: false,
                status: crate::types::CopyIfUnchangedStatus::Failed,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn paste(&self, _ctx: &Context, option: PasteOption) -> PasteResult {
        self.invoke("Paste", &option)
            .unwrap_or_else(|e| PasteResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn get_trigger_keywords(&self, _ctx: &Context) -> GetTriggerKeywordsResult {
        self.invoke("GetTriggerKeywords", &GetTriggerKeywordsOption {})
            .unwrap_or_default()
    }

    pub fn register_trigger_keyword(
        &self,
        _ctx: &Context,
        option: RegisterTriggerKeywordOption,
    ) -> RegisterTriggerKeywordResult {
        self.invoke("RegisterTriggerKeyword", &option)
            .unwrap_or_default()
    }

    pub fn unregister_trigger_keyword(
        &self,
        _ctx: &Context,
        option: UnregisterTriggerKeywordOption,
    ) -> UnregisterTriggerKeywordResult {
        self.invoke("UnregisterTriggerKeyword", &option)
            .unwrap_or_default()
    }

    pub fn list_query_hotkeys(&self, _ctx: &Context) -> ListQueryHotkeysResult {
        self.invoke("ListQueryHotkeys", &ListQueryHotkeysOption {})
            .unwrap_or_else(|e| ListQueryHotkeysResult {
                success: false,
                err_msg: e,
                hotkeys: Vec::new(),
            })
    }

    /// Proceed only if the calling launcher received an explicit confirmation.
    pub fn confirm(&self, _ctx: &Context, option: ConfirmOption) -> ConfirmResult {
        self.invoke("Confirm", &option)
            .unwrap_or_else(|e| ConfirmResult {
                confirmed: false,
                err_msg: e,
            })
    }

    pub fn prompt_query_hotkey(
        &self,
        _ctx: &Context,
        option: PromptQueryHotkeyOption,
    ) -> PromptQueryHotkeyResult {
        self.invoke("PromptQueryHotkey", &option)
            .unwrap_or_else(|e| PromptQueryHotkeyResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn show_toast_msg(
        &self,
        _ctx: &Context,
        mut option: ShowToastMsgOption,
    ) -> ShowToastMsgResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct Action {
            name: String,
            context_data: crate::types::ContextData,
            callback_id: String,
        }
        #[derive(Serialize)]
        struct Request<'a> {
            #[serde(flatten)]
            option: ShowToastMsgOption,
            #[serde(rename = "Action", skip_serializing_if = "Option::is_none")]
            action: Option<&'a Action>,
        }

        let action = option.action.take().map(|action| Action {
            name: action.name,
            context_data: action.context_data,
            callback_id: callback::register_toast_action(action.callback),
        });
        let request = Request {
            option,
            action: action.as_ref(),
        };
        let result = self
            .invoke("ShowToastMsg", &request)
            .unwrap_or_else(|e| ShowToastMsgResult {
                success: false,
                err_msg: e,
            });
        if !result.success {
            if let Some(action) = action {
                callback::take_toast_action(&action.callback_id);
            }
        }
        result
    }

    pub fn show_toolbar_msg(&self, _ctx: &Context, msg: ToolbarMsg) {
        let _: Result<String, _> = self.invoke("ShowToolbarMsg", &msg);
    }

    pub fn clear_toolbar_msg(&self, _ctx: &Context, toolbar_msg_id: impl Into<String>) {
        #[derive(Serialize)]
        struct Params {
            #[serde(rename = "toolbarMsgId")]
            toolbar_msg_id: String,
        }
        let _: Result<String, _> = self.invoke(
            "ClearToolbarMsg",
            &Params {
                toolbar_msg_id: toolbar_msg_id.into(),
            },
        );
    }

    /// Mark this plugin's item as read without executing its action.
    pub fn mark_attention_read(
        &self,
        _ctx: &Context,
        option: MarkAttentionReadOption,
    ) -> MarkAttentionReadResult {
        self.invoke("MarkAttentionRead", &option).unwrap_or_default()
    }

    pub fn push_attention(&self, _ctx: &Context, req: PushAttentionRequest) {
        let _: Result<String, _> = self.invoke("PushAttention", &req);
    }

    pub fn open_url(&self, _ctx: &Context, option: OpenUrlOption) -> OpenUrlResult {
        self.invoke("OpenURL", &option)
            .unwrap_or_else(|e| OpenUrlResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn refresh_query(&self, _ctx: &Context, param: RefreshQueryParam) {
        let _: Result<String, _> = self.invoke("RefreshQuery", &param);
    }

    pub fn change_query(&self, _ctx: &Context, query: PlainQuery) {
        let _: Result<String, _> = self.invoke("ChangeQuery", &query);
    }

    pub fn push_results(
        &self,
        _ctx: &Context,
        query: crate::types::Query,
        results: Vec<QueryResult>,
    ) -> bool {
        #[derive(Serialize)]
        struct Params {
            query: crate::types::Query,
            results: Vec<QueryResult>,
        }
        let target_ctx = Context::new(query.session_id.clone(), query.id.clone());
        let preview_ids: Vec<String> = results
            .iter()
            .filter_map(|row| {
                (!row.preview.wox_view_id.is_empty()).then(|| row.preview.wox_view_id.clone())
            })
            .collect();
        let accepted = self
            .invoke(
                "PushResults",
                &Params { query, results },
            )
            .unwrap_or(false);
        if accepted {
            for doc_id in preview_ids {
                callback::bind_row_preview(&target_ctx, &doc_id);
            }
        }
        accepted
    }

    pub fn update_result(&self, ctx: &Context, result: UpdatableResult) -> bool {
        let updated = self.invoke("UpdateResult", &result).unwrap_or(false);
        if updated {
            if let Some(preview) = &result.preview {
                callback::bind_row_preview(ctx, &preview.wox_view_id);
            }
        }
        updated
    }

    pub fn update_plugin_preview(
        &self,
        _ctx: &Context,
        option: UpdatePluginPreviewOption,
    ) -> UpdatePluginPreviewResult {
        self.invoke("UpdatePluginPreview", &option)
            .unwrap_or_default()
    }

    pub fn update_plugin_preview_data(
        &self,
        _ctx: &Context,
        option: UpdatePluginPreviewDataOption,
    ) -> UpdatePluginPreviewDataResult {
        self.invoke("UpdatePluginPreviewData", &option)
            .unwrap_or_default()
    }

    pub fn get_theme_colors(&self, _ctx: &Context) -> GetThemeColorsResult {
        self.invoke("GetThemeColors", &serde_json::json!({}))
            .unwrap_or_default()
    }

    pub fn hide_app(&self, _ctx: &Context) {
        let _: Result<String, _> = self.invoke("HideApp", &serde_json::json!({}));
    }

    pub fn show_app(&self, _ctx: &Context) {
        let _: Result<String, _> = self.invoke("ShowApp", &serde_json::json!({}));
    }

    pub fn is_visible(&self, _ctx: &Context) -> bool {
        self.invoke("IsVisible", &serde_json::json!({}))
            .unwrap_or(false)
    }

    pub fn action<F>(
        &self,
        ctx: &Context,
        name: impl Into<String>,
        handler: F,
    ) -> QueryResultAction
    where
        F: Fn(&Context, &WoxApi, ActionContext) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("act");
        self.action_with_id(ctx, id, name, handler)
    }

    pub fn action_with_id<F>(
        &self,
        ctx: &Context,
        id: impl Into<String>,
        name: impl Into<String>,
        handler: F,
    ) -> QueryResultAction
    where
        F: Fn(&Context, &WoxApi, ActionContext) + Send + Sync + 'static,
    {
        let mut action = QueryResultAction::new(id, name);
        action.host_callback_id = callback::next_callback_id("cb");
        callback::bind_action(
            &ctx.session_id,
            &ctx.query_id,
            action.id.clone(),
            action.host_callback_id.clone(),
            Box::new(handler),
        );
        action
    }

    pub fn form_action<F>(
        &self,
        ctx: &Context,
        name: impl Into<String>,
        handler: F,
    ) -> QueryResultAction
    where
        F: Fn(&Context, &WoxApi, FormActionContext) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("form");
        self.form_action_with_id(ctx, id, name, handler)
    }

    pub fn form_action_with_id<F>(
        &self,
        ctx: &Context,
        id: impl Into<String>,
        name: impl Into<String>,
        handler: F,
    ) -> QueryResultAction
    where
        F: Fn(&Context, &WoxApi, FormActionContext) + Send + Sync + 'static,
    {
        let mut action = QueryResultAction::new(id, name);
        action.host_callback_id = callback::next_callback_id("cb");
        callback::bind_form_action(
            &ctx.session_id,
            &ctx.query_id,
            action.id.clone(),
            action.host_callback_id.clone(),
            Box::new(handler),
        );
        action.action_type = crate::types::QueryResultActionType::Form;
        action
    }

    pub fn wox_view_preview<F>(
        &self,
        document_id: impl Into<String>,
        data: impl Into<String>,
        handler: F,
    ) -> WoxPreview
    where
        F: Fn(&Context, &WoxApi, String, String, WoxViewPreviewEvent) + Send + Sync + 'static,
    {
        let doc_id = document_id.into();
        callback::register_wox_view_event(doc_id.clone(), Box::new(handler));
        WoxPreview::wox_view(doc_id, data)
    }

    /// Deprecated: Set `QueryResult.restore` on restorable results and implement
    /// `WoxPlugin::restore_query_result` instead of registering `on_mru_restore` during `init`.
    pub fn on_mru_restore<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi, MRUData) -> Option<QueryResult> + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("mru");
        callback::register_mru_restore(id.clone(), Box::new(handler));
        let _: Result<String, _> = self.invoke("OnMRURestore", &serde_json::json!({ "callbackId": id }));
    }

    pub fn on_unload<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("unload");
        callback::register_unload(id.clone(), Box::new(handler));
        let _: Result<String, _> = self.invoke("OnUnload", &serde_json::json!({ "callbackId": id }));
    }

    pub fn on_setting_changed<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi, String, String) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("setting");
        callback::register_setting_changed(id.clone(), Box::new(handler));
        let _: Result<String, _> =
            self.invoke("OnSettingChanged", &serde_json::json!({ "callbackId": id }));
    }

    /// Registers a callback that supplies dynamic setting definitions by key.
    /// Return `PluginSettingDefinitionItem::empty()` to hide the placeholder.
    pub fn on_get_dynamic_setting<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi, String) -> crate::types::PluginSettingDefinitionItem
            + Send
            + Sync
            + 'static,
    {
        let id = callback::next_callback_id("dynamic_setting");
        callback::register_dynamic_setting(id.clone(), Box::new(handler));
        let _: Result<String, _> =
            self.invoke("OnGetDynamicSetting", &serde_json::json!({ "callbackId": id }));
    }

    /// Subscribe once during Init to the hotkeys configured for this plugin.
    pub fn on_hotkey(&self, _ctx: &Context, option: OnHotkeyOption) -> OnHotkeyResult {
        let id = callback::next_callback_id("hotkey");
        let result = self
            .invoke::<_, OnHotkeyResult>("OnHotkey", &serde_json::json!({"CallbackId": id}))
            .unwrap_or_else(|err_msg| OnHotkeyResult {
                success: false,
                err_msg,
            });
        if result.success {
            callback::register_hotkey(id, option.callback);
        }
        result
    }

    pub fn on_enter_plugin_query<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("enter");
        callback::register_enter_query(id.clone(), Box::new(handler));
        let _: Result<String, _> =
            self.invoke("OnEnterPluginQuery", &serde_json::json!({ "callbackId": id }));
    }

    pub fn on_leave_plugin_query<F>(&self, _ctx: &Context, handler: F)
    where
        F: Fn(&Context, &WoxApi) + Send + Sync + 'static,
    {
        let id = callback::next_callback_id("leave");
        callback::register_leave_query(id.clone(), Box::new(handler));
        let _: Result<String, _> =
            self.invoke("OnLeavePluginQuery", &serde_json::json!({ "callbackId": id }));
    }

    pub fn list_dir(&self, _ctx: &Context, option: ListDirOption) -> ListDirResult {
        self.invoke("ListDir", &option)
            .unwrap_or_else(|e| ListDirResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn stat_path(&self, _ctx: &Context, option: StatPathOption) -> StatPathResult {
        self.invoke("StatPath", &option)
            .unwrap_or_else(|e| StatPathResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn read_file(&self, _ctx: &Context, option: ReadFileOption) -> ReadFileResult {
        self.invoke("ReadFile", &option)
            .unwrap_or_else(|e| ReadFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn open_folder(&self, _ctx: &Context, option: OpenFolderOption) -> OpenFolderResult {
        self.invoke("OpenFolder", &option)
            .unwrap_or_else(|e| OpenFolderResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn request_filesystem_permission(
        &self,
        _ctx: &Context,
        option: FilesystemPermissionRequestOption,
    ) -> FilesystemPermissionRequestResult {
        let res = self
            .invoke("RequestFilesystemPermission", &option)
            .unwrap_or_else(|e| FilesystemPermissionRequestResult {
                success: false,
                err_msg: e,
                ..Default::default()
            });
        finalize_filesystem_permission_result(&option, res)
    }

    pub fn list_filesystem_permissions(
        &self,
        _ctx: &Context,
        option: ListFilesystemPermissionsOption,
    ) -> ListFilesystemPermissionsResult {
        self.invoke("ListFilesystemPermissions", &option)
            .unwrap_or_else(|e| ListFilesystemPermissionsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn revoke_filesystem_permission(
        &self,
        _ctx: &Context,
        option: RevokeFilesystemPermissionOption,
    ) -> RevokeFilesystemPermissionResult {
        self.invoke("RevokeFilesystemPermission", &option)
            .unwrap_or_else(|e| RevokeFilesystemPermissionResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn write_file(&self, _ctx: &Context, option: WriteFileOption) -> WriteFileResult {
        self.invoke("WriteFile", &option)
            .unwrap_or_else(|e| WriteFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn create_dir(&self, _ctx: &Context, option: CreateDirOption) -> CreateDirResult {
        self.invoke("CreateDir", &option)
            .unwrap_or_else(|e| CreateDirResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn move_path(&self, _ctx: &Context, option: MovePathOption) -> MovePathResult {
        self.invoke("MovePath", &option)
            .unwrap_or_else(|e| MovePathResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn delete_path(&self, _ctx: &Context, option: DeletePathOption) -> DeletePathResult {
        self.invoke("DeletePath", &option)
            .unwrap_or_else(|e| DeletePathResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    /// Plugin SQLite lives in the plugin's machine-local cache directory: it is NOT synced across
    /// devices, stays on this machine only, and MAY BE DELETED (cache cleanup or uninstall). Keep only
    /// rebuildable data (indexes, offline catalogs) here; use `get_setting` / `set_setting` (and
    /// `SettingDefinitions`) for configuration and persistent preferences.
    pub fn db_exec(&self, _ctx: &Context, option: DbExecOption) -> DbExecResult {
        self.invoke("DBExec", &option).unwrap_or_else(|e| DbExecResult {
            err_msg: e,
            ..Default::default()
        })
    }

    /// Reads from plugin SQLite, which is machine-local, not synced and may be deleted; see `db_exec`.
    pub fn db_query(&self, _ctx: &Context, option: DbQueryOption) -> DbQueryResult {
        self.invoke("DBQuery", &option)
            .unwrap_or_else(|e| DbQueryResult {
                err_msg: e,
                ..Default::default()
            })
    }

    /// Removes a plugin SQLite database; see `db_exec` for the cache-only storage contract.
    pub fn db_delete(&self, _ctx: &Context, option: DbDeleteOption) -> DbDeleteResult {
        self.invoke("DBDelete", &option)
            .unwrap_or_else(|e| DbDeleteResult {
                success: false,
                err_msg: e,
            })
    }

    /// Atomically swaps plugin SQLite databases; see `db_exec` for the cache-only storage contract.
    pub fn db_rename(&self, _ctx: &Context, option: DbRenameOption) -> DbRenameResult {
        self.invoke("DBRename", &option)
            .unwrap_or_else(|e| DbRenameResult {
                success: false,
                err_msg: e,
            })
    }

    /// Downloaded files are machine-local cache: not cloud-synced and may be deleted at any time.
    /// Starts a background download. `on_progress` runs for every status change; once the download
    /// completes it is called again for as long as it returns true, so post-processing can be split
    /// into short steps that never block queries.
    pub fn start_download<F>(
        &self,
        _ctx: &Context,
        option: StartDownloadOption,
        on_progress: F,
    ) -> StartDownloadResult
    where
        F: Fn(&Context, &WoxApi, DownloadStatus) -> bool + Send + Sync + 'static,
    {
        #[derive(Serialize)]
        struct StartDownloadRequest {
            #[serde(flatten)]
            option: StartDownloadOption,
            #[serde(rename = "CallbackID")]
            callback_id: String,
        }

        let callback_id = callback::next_callback_id("dl");
        callback::register_download_progress(callback_id.clone(), Box::new(on_progress));
        let res: Result<StartDownloadResult, String> = self.invoke(
            "StartDownload",
            &StartDownloadRequest {
                option,
                callback_id: callback_id.clone(),
            },
        );
        match res {
            // A job that was already running keeps its original callback.
            Ok(out) if !out.success || out.already_running => {
                callback::release_download_progress(&callback_id);
                out
            }
            Ok(out) => out,
            Err(e) => {
                callback::release_download_progress(&callback_id);
                StartDownloadResult {
                    err_msg: e,
                    ..Default::default()
                }
            }
        }
    }

    pub fn get_download_status(
        &self,
        _ctx: &Context,
        option: GetDownloadStatusOption,
    ) -> GetDownloadStatusResult {
        self.invoke("GetDownloadStatus", &option)
            .unwrap_or_else(|e| GetDownloadStatusResult {
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn cancel_download(&self, _ctx: &Context, option: CancelDownloadOption) -> CancelDownloadResult {
        self.invoke("CancelDownload", &option)
            .unwrap_or_else(|e| CancelDownloadResult {
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn delete_download_cache(
        &self,
        _ctx: &Context,
        option: DeleteDownloadCacheOption,
    ) -> DeleteDownloadCacheResult {
        self.invoke("DeleteDownloadCache", &option)
            .unwrap_or_else(|e| DeleteDownloadCacheResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn open_archive(&self, _ctx: &Context, option: OpenArchiveOption) -> OpenArchiveResult {
        self.invoke("OpenArchive", &option)
            .unwrap_or_else(|e| OpenArchiveResult {
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn read_next_archive_entry(
        &self,
        _ctx: &Context,
        option: ReadNextArchiveEntryOption,
    ) -> ReadNextArchiveEntryResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct RawArchiveRequest {
            handle: String,
            #[serde(skip_serializing_if = "is_zero_usize")]
            max_bytes: usize,
            binary: bool,
            #[serde(skip_serializing_if = "std::ops::Not::not")]
            raw_buffer: bool,
        }

        #[derive(Deserialize, Default)]
        #[serde(default, rename_all = "PascalCase")]
        struct RawArchiveResponse {
            success: bool,
            #[serde(rename = "EOF")]
            eof: bool,
            name: String,
            size: i64,
            data: String,
            data_base64: String,
            truncated: bool,
            err_msg: String,
            raw_ptr: u32,
            raw_len: u32,
        }

        fn is_zero_usize(v: &usize) -> bool {
            *v == 0
        }

        let req = RawArchiveRequest {
            handle: option.handle,
            max_bytes: option.max_bytes,
            binary: option.binary,
            raw_buffer: !option.binary,
        };
        let resp: RawArchiveResponse = match self.invoke("ReadNextArchiveEntry", &req) {
            Ok(resp) => resp,
            Err(e) => {
                return ReadNextArchiveEntryResult {
                    err_msg: e,
                    ..Default::default()
                };
            }
        };

        #[allow(unused_mut)]
        let mut data = resp.data;
        #[cfg(target_arch = "wasm32")]
        if resp.raw_ptr != 0 && resp.raw_len > 0 {
            // Host allocated this buffer with guest_alloc(size, align=1); reclaim ownership directly
            // to skip JSON string escaping/unescaping overhead on multi-MB entries.
            let bytes = unsafe {
                Vec::from_raw_parts(
                    resp.raw_ptr as *mut u8,
                    resp.raw_len as usize,
                    resp.raw_len as usize,
                )
            };
            data = match String::from_utf8(bytes) {
                Ok(s) => s,
                Err(e) => String::from_utf8_lossy(e.as_bytes()).into_owned(),
            };
        }

        ReadNextArchiveEntryResult {
            success: resp.success,
            eof: resp.eof,
            name: resp.name,
            size: resp.size,
            data,
            data_base64: resp.data_base64,
            truncated: resp.truncated,
            err_msg: resp.err_msg,
        }
    }

    pub fn close_archive(&self, _ctx: &Context, option: CloseArchiveOption) -> CloseArchiveResult {
        self.invoke("CloseArchive", &option)
            .unwrap_or_else(|e| CloseArchiveResult {
                success: false,
                err_msg: e,
            })
    }

    // -----------------------------------------------------------------------
    // Plugin-private durable DataFolder files
    // -----------------------------------------------------------------------

    pub fn read_data_file(
        &self,
        _ctx: &Context,
        option: ReadDataFileOption,
    ) -> ReadDataFileResult {
        self.invoke("ReadDataFile", &option)
            .unwrap_or_else(|e| ReadDataFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn write_data_file(
        &self,
        _ctx: &Context,
        option: WriteDataFileOption,
    ) -> WriteDataFileResult {
        self.invoke("WriteDataFile", &option)
            .unwrap_or_else(|e| WriteDataFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn delete_data_file(
        &self,
        _ctx: &Context,
        option: DeleteDataFileOption,
    ) -> DeleteDataFileResult {
        self.invoke("DeleteDataFile", &option)
            .unwrap_or_else(|e| DeleteDataFileResult {
                success: false,
                err_msg: e,
            })
    }

    pub fn list_data_files(
        &self,
        _ctx: &Context,
        option: ListDataFilesOption,
    ) -> ListDataFilesResult {
        self.invoke("ListDataFiles", &option)
            .unwrap_or_else(|e| ListDataFilesResult {
                success: false,
                err_msg: e,
                files: Vec::<DataFileEntry>::new(),
                ..Default::default()
            })
    }

    pub fn copy_file_to_data(
        &self,
        _ctx: &Context,
        option: CopyFileToDataOption,
    ) -> CopyFileToDataResult {
        self.invoke("CopyFileToData", &option)
            .unwrap_or_else(|e| CopyFileToDataResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn ensure_data_file(
        &self,
        _ctx: &Context,
        option: EnsureDataFileOption,
    ) -> EnsureDataFileResult {
        self.invoke("EnsureDataFile", &option)
            .unwrap_or_else(|e| EnsureDataFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn sync_data_file(
        &self,
        _ctx: &Context,
        option: SyncDataFileOption,
    ) -> SyncDataFileResult {
        self.invoke("SyncDataFile", &option)
            .unwrap_or_else(|e| SyncDataFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn open_data_file(
        &self,
        _ctx: &Context,
        option: OpenDataFileOption,
    ) -> OpenDataFileResult {
        self.invoke("OpenDataFile", &option)
            .unwrap_or_else(|e| OpenDataFileResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    // -----------------------------------------------------------------------
    // Settings batching, string matching, deep links, plugin tools, result actions
    // -----------------------------------------------------------------------

    pub fn list_settings(&self, _ctx: &Context, option: ListSettingsOption) -> ListSettingsResult {
        self.invoke("ListSettings", &option)
            .unwrap_or_else(|e| ListSettingsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn set_settings(&self, _ctx: &Context, option: SetSettingsOption) -> SetSettingsResult {
        self.invoke("SetSettings", &option)
            .unwrap_or_else(|e| SetSettingsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn match_strings(&self, _ctx: &Context, option: MatchStringsOption) -> MatchStringsResult {
        self.invoke("MatchStrings", &option)
            .unwrap_or_else(|e| MatchStringsResult {
                success: false,
                err_msg: e,
                ..Default::default()
            })
    }

    pub fn on_deep_link(&self, _ctx: &Context, handler: callback::DeepLinkHandler) {
        let callback_id = callback::next_callback_id("deep_link");
        callback::register_deep_link(callback_id.clone(), handler);
        let _: Result<serde_json::Value, String> = self.invoke(
            "OnDeepLink",
            &serde_json::json!({ "callbackId": callback_id }),
        );
    }

    #[deprecated(note = "Declare static PluginTools in plugin.json instead.")]
    pub fn register_plugin_tool(
        &self,
        _ctx: &Context,
        tool: PluginToolDescriptor,
        handler: callback::PluginToolHandler,
    ) -> RegisterPluginToolResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct RegisterPluginToolRequest {
            tool: PluginToolDescriptor,
            callback_id: String,
        }
        let callback_id = callback::next_callback_id("plugin_tool");
        callback::register_plugin_tool(callback_id.clone(), handler);
        self.invoke("RegisterPluginTool", &RegisterPluginToolRequest { tool, callback_id })
            .unwrap_or_else(|e| RegisterPluginToolResult {
                error: Some(PluginToolError {
                    code: "execution_failed".to_string(),
                    message: e,
                }),
            })
    }

    #[deprecated(note = "Declare static PluginTools in plugin.json instead.")]
    pub fn unregister_plugin_tool(
        &self,
        _ctx: &Context,
        option: UnregisterPluginToolOption,
    ) -> UnregisterPluginToolResult {
        self.invoke("UnregisterPluginTool", &option)
            .unwrap_or_else(|e| UnregisterPluginToolResult {
                error: Some(PluginToolError {
                    code: "execution_failed".to_string(),
                    message: e,
                }),
            })
    }

    #[deprecated(note = "Declare static ResultActions in plugin.json instead.")]
    pub fn register_result_action(
        &self,
        _ctx: &Context,
        action: ResultActionDescriptor,
        handler: callback::ResultActionHandler,
    ) -> RegisterResultActionResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct RegisterResultActionRequest {
            action: ResultActionDescriptor,
            callback_id: String,
        }
        let callback_id = callback::next_callback_id("result_action");
        callback::register_result_action(callback_id.clone(), handler);
        self.invoke(
            "RegisterResultAction",
            &RegisterResultActionRequest {
                action,
                callback_id,
            },
        )
        .unwrap_or_else(|e| RegisterResultActionResult {
            success: false,
            err_msg: e,
        })
    }

    #[deprecated(note = "Declare static ResultActions in plugin.json instead.")]
    pub fn register_result_form_action(
        &self,
        _ctx: &Context,
        action: ResultActionDescriptor,
        handler: callback::ResultFormActionHandler,
    ) -> RegisterResultActionResult {
        #[derive(Serialize)]
        #[serde(rename_all = "PascalCase")]
        struct RegisterResultActionRequest {
            action: ResultActionDescriptor,
            callback_id: String,
        }
        let callback_id = callback::next_callback_id("result_form_action");
        callback::register_result_form_action(callback_id.clone(), handler);
        self.invoke(
            "RegisterResultAction",
            &RegisterResultActionRequest {
                action,
                callback_id,
            },
        )
        .unwrap_or_else(|e| RegisterResultActionResult {
            success: false,
            err_msg: e,
        })
    }

    #[deprecated(note = "Declare static ResultActions in plugin.json instead.")]
    pub fn unregister_result_action(
        &self,
        _ctx: &Context,
        option: UnregisterResultActionOption,
    ) -> UnregisterResultActionResult {
        self.invoke("UnregisterResultAction", &option)
            .unwrap_or_else(|e| UnregisterResultActionResult {
                success: false,
                err_msg: e,
            })
    }
}

/// Guards against older Wox Core builds that ignore `Access` and treat `read_write` requests as read-only.
pub(crate) fn finalize_filesystem_permission_result(
    option: &FilesystemPermissionRequestOption,
    res: FilesystemPermissionRequestResult,
) -> FilesystemPermissionRequestResult {
    let wants_write = option.access == Some(FilesystemAccessMode::ReadWrite);
    if wants_write && res.access != Some(FilesystemAccessMode::ReadWrite) {
        return FilesystemPermissionRequestResult {
            success: false,
            access: res.access,
            granted_paths: Vec::new(),
            granted_write_paths: Vec::new(),
            denied_paths: option.paths.clone(),
            error_code: Some(FilesystemErrorCode::Unsupported),
            err_msg: if res.err_msg.is_empty() {
                "Wox core does not support filesystem_write permissions".to_string()
            } else {
                res.err_msg
            },
        };
    }
    res
}

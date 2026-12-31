use crate::api::{Context, WoxApi};
use crate::callback;
use crate::types::{
    ActionContext, FormActionContext, InitParams, MRUData, PluginAlarm, Query,
    RestoreQueryResultRequest, WindowEvent, WoxViewPreviewEvent,
};
use crate::WoxPlugin;
use serde::de::DeserializeOwned;
use serde::{Deserialize, Serialize};
use std::alloc::{alloc, dealloc, Layout};
use std::slice;
use std::sync::atomic::{AtomicBool, Ordering};

mod query_response;

pub const WOX_ABI_VERSION: u32 = 1;

static QUERY_CANCEL_PROBE: AtomicBool = AtomicBool::new(false);

struct QueryCancelProbeGuard;

impl Drop for QueryCancelProbeGuard {
    fn drop(&mut self) {
        QUERY_CANCEL_PROBE.store(false, Ordering::Relaxed);
    }
}

#[cfg(target_arch = "wasm32")]
#[link(wasm_import_module = "wox")]
extern "C" {
    fn wox_api(req_ptr: u32, req_len: u32) -> u64;
}

pub(crate) fn query_is_canceled() -> bool {
    QUERY_CANCEL_PROBE.load(Ordering::Relaxed) && unsafe { wox_api(0, 0) != 0 }
}

#[cfg(not(target_arch = "wasm32"))]
unsafe fn wox_api(_req_ptr: u32, _req_len: u32) -> u64 {
    0
}

#[derive(Deserialize)]
#[serde(default)]
struct GuestEnvelope {
    method: String,
    #[serde(rename = "sessionId")]
    session_id: String,
    #[serde(rename = "queryId")]
    query_id: String,
    #[serde(rename = "queryCancelProbe")]
    query_cancel_probe: bool,
    params: serde_json::Value,
}

impl Default for GuestEnvelope {
    fn default() -> Self {
        Self {
            method: String::new(),
            session_id: String::new(),
            query_id: String::new(),
            query_cancel_probe: false,
            params: serde_json::Value::Null,
        }
    }
}

#[derive(Serialize)]
struct GuestResponse<T: Serialize> {
    #[serde(skip_serializing_if = "Option::is_none")]
    result: Option<T>,
    #[serde(skip_serializing_if = "String::is_empty")]
    error: String,
}

#[derive(Serialize)]
struct HostAPIRequest<'a, P: Serialize> {
    method: &'a str,
    params: &'a P,
}

#[derive(Deserialize, Default)]
#[serde(default)]
struct HostAPIResponse<R> {
    result: R,
    error: String,
}

pub fn pack_ptr_len(ptr: u32, len: u32) -> u64 {
    ((ptr as u64) << 32) | (len as u64)
}

pub fn unpack_ptr_len(packed: u64) -> (u32, u32) {
    ((packed >> 32) as u32, (packed & 0xffff_ffff) as u32)
}

pub fn guest_alloc(size: u32) -> u32 {
    if size == 0 {
        return 0;
    }
    let Ok(layout) = Layout::from_size_align(size as usize, 1) else {
        return 0;
    };
    unsafe { alloc(layout) as u32 }
}

pub fn guest_free(ptr: u32, size: u32) {
    if ptr == 0 || size == 0 {
        return;
    }
    if let Ok(layout) = Layout::from_size_align(size as usize, 1) {
        unsafe { dealloc(ptr as *mut u8, layout) };
    }
}

pub fn call_wox_api<P: Serialize, R: DeserializeOwned + Default>(
    method: &str,
    params: &P,
) -> Result<R, String> {
    let payload = serde_json::to_vec(&HostAPIRequest { method, params })
        .map_err(|e| format!("failed to serialize wox_api request: {e}"))?;
    let packed = unsafe { wox_api(payload.as_ptr() as u32, payload.len() as u32) };
    if packed == 0 {
        return Err("wox_api returned null".to_string());
    }
    let (res_ptr, res_len) = unpack_ptr_len(packed);
    let bytes = unsafe { slice::from_raw_parts(res_ptr as *const u8, res_len as usize) }.to_vec();
    guest_free(res_ptr, res_len);

    let parsed: HostAPIResponse<R> = serde_json::from_slice(&bytes)
        .map_err(|e| format!("failed to deserialize wox_api response: {e}"))?;
    if !parsed.error.is_empty() {
        return Err(parsed.error);
    }
    Ok(parsed.result)
}

#[derive(Deserialize)]
#[serde(rename_all = "PascalCase")]
struct CallbackEvent<T> {
    callback_id: String,
    event: T,
}

// Preserve guest errors in the ABI envelope, including failures to decode a callback.
fn write_plugin_result<T: Serialize>(result: crate::PluginResult<T>) -> u64 {
    match result {
        Ok(value) => write_response(GuestResponse {
            result: Some(value),
            error: String::new(),
        }),
        Err(error) => write_response(GuestResponse::<()> {
            result: None,
            error,
        }),
    }
}

fn write_response<T: Serialize>(resp: GuestResponse<T>) -> u64 {
    write_response_bytes(serde_json::to_vec(&resp))
}

// Transfer a complete envelope to the host, including serialization failures.
fn write_response_bytes(encoded: serde_json::Result<Vec<u8>>) -> u64 {
    let bytes = encoded.unwrap_or_else(|e| {
        serde_json::to_vec(&GuestResponse::<()> {
            result: None,
            error: format!("failed to marshal response: {e}"),
        })
        .unwrap_or_default()
    });
    let ptr = guest_alloc(bytes.len() as u32);
    if ptr == 0 && !bytes.is_empty() {
        return 0;
    }
    unsafe {
        std::ptr::copy_nonoverlapping(bytes.as_ptr(), ptr as *mut u8, bytes.len());
    }
    pack_ptr_len(ptr, bytes.len() as u32)
}

// Decode the optional binding separately so plugin callbacks see only their public action context.
fn dispatch_result_action<A: DeserializeOwned>(
    params: serde_json::Value,
    invoke: impl FnOnce(&str, A) -> bool,
) -> u64 {
    #[derive(Deserialize)]
    struct Dispatch<A> {
        #[serde(default, rename = "HostCallbackId")]
        binding: String,
        #[serde(flatten)]
        action: A,
    }

    let error = match serde_json::from_value::<Dispatch<A>>(params) {
        Ok(dispatch) => {
            if invoke(&dispatch.binding, dispatch.action) {
                String::new()
            } else {
                "action callback unavailable".to_owned()
            }
        }
        Err(err) => format!("invalid action payload: {err}"),
    };
    write_response(GuestResponse {
        result: error.is_empty().then_some(""),
        error,
    })
}

pub(crate) fn dispatch_restore_query_result<P: WoxPlugin>(
    plugin: &mut P,
    ctx: &Context,
    api: &WoxApi,
    params: &serde_json::Value,
) -> crate::PluginResult<Option<crate::types::QueryResult>> {
    let request: RestoreQueryResultRequest = params
        .get("Request")
        .cloned()
        .and_then(|v| serde_json::from_value(v).ok())
        .unwrap_or_default();
    plugin.restore_query_result(ctx, api, request)
}

pub(crate) fn dispatch_mru_restore(
    ctx: &Context,
    api: &WoxApi,
    params: &serde_json::Value,
) -> Option<crate::types::QueryResult> {
    let data: MRUData = params
        .get("MRUData")
        .cloned()
        .and_then(|v| serde_json::from_value(v).ok())
        .unwrap_or_default();
    let cb_id = params
        .get("CallbackId")
        .and_then(|v| v.as_str())
        .unwrap_or_default();
    callback::invoke_mru_restore(ctx, api, cb_id, data)
}

pub fn handle_host_call<P: WoxPlugin>(plugin: &mut P, req_ptr: u32, req_len: u32) -> u64 {
    let slice = if req_ptr == 0 || req_len == 0 {
        &[][..]
    } else {
        unsafe { slice::from_raw_parts(req_ptr as *const u8, req_len as usize) }
    };
    let env: GuestEnvelope = match serde_json::from_slice(slice) {
        Ok(v) => v,
        Err(e) => {
            return write_response(GuestResponse::<()> {
                result: None,
                error: format!("invalid request envelope: {e}"),
            });
        }
    };

    let ctx = Context::new(env.session_id, env.query_id);
    let api = WoxApi;
    // ABI v1 hosts before preview bindings identify a document by session and query alone.
    let preview_binding = env
        .params
        .get("PreviewBindingId")
        .and_then(|v| v.as_u64())
        .unwrap_or_default();

    match env.method.as_str() {
        "init" => {
            let params: InitParams = serde_json::from_value(env.params).unwrap_or_default();
            match plugin.init(&ctx, &api, params) {
                Ok(()) => write_response(GuestResponse {
                    result: Some(""),
                    error: String::new(),
                }),
                Err(err) => write_response(GuestResponse::<()> {
                    result: None,
                    error: err,
                }),
            }
        }
        "query" => {
            let query: Query = match serde_json::from_value(env.params) {
                Ok(q) => q,
                Err(e) => {
                    return write_response(GuestResponse::<()> {
                        result: None,
                        error: format!("invalid query payload: {e}"),
                    });
                }
            };
            QUERY_CANCEL_PROBE.store(env.query_cancel_probe, Ordering::Relaxed);
            let _cancel_probe = QueryCancelProbeGuard;
            match plugin.query(&ctx, &api, query) {
                Ok(resp) => {
                    if let Some(preview) = &resp.plugin_preview {
                        callback::bind_plugin_preview(&ctx, &preview.wox_view_id, preview_binding);
                    }
                    for row in &resp.results {
                        callback::bind_row_preview(&ctx, &row.preview.wox_view_id);
                    }
                    let envelope = GuestResponse {
                        result: Some(resp),
                        error: String::new(),
                    };
                    if env.query_cancel_probe {
                        // Older hosts omit the flag. Keep SDK-internal polling on the original import.
                        write_response_bytes(query_response::encode(&envelope, query_is_canceled))
                    } else {
                        write_response(envelope)
                    }
                }
                Err(err) => write_response(GuestResponse::<()> {
                    result: None,
                    error: err,
                }),
            }
        }
        "action" => dispatch_result_action(env.params, |binding, act: ActionContext| {
            let id = act.action_id.clone();
            callback::invoke_bound_action(&ctx, &api, &id, binding, act)
        }),
        "formAction" => dispatch_result_action(env.params, |binding, act: FormActionContext| {
            let id = act.action_id.clone();
            callback::invoke_bound_form_action(&ctx, &api, &id, binding, act)
        }),
        "releaseQueryResults" => {
            let sid = env
                .params
                .get("SessionId")
                .and_then(|v| v.as_str())
                .unwrap_or(&ctx.session_id);
            let qid = env
                .params
                .get("QueryId")
                .and_then(|v| v.as_str())
                .unwrap_or(&ctx.query_id);
            callback::release_query_results(sid, qid);
            if let Some(binding) = env
                .params
                .get("DiscardPreviewBindingId")
                .and_then(|v| v.as_u64())
            {
                callback::discard_preview_candidate(binding);
            }
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onUnload" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            callback::invoke_unload(&ctx, &api, cb_id);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onPluginSettingChange" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let key = env
                .params
                .get("Key")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            let val = env
                .params
                .get("Value")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            callback::invoke_setting_changed(&ctx, &api, cb_id, key, val);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "openSettingPage" | "settingPageReady" | "settingPageEvent" | "releaseSettingPage" => {
            match crate::setting_page::dispatch(&ctx, &api, &env.method, env.params) {
                Ok(value) => write_response(GuestResponse { result: Some(value), error: String::new() }),
                Err(error) => write_response(GuestResponse::<()> { result: None, error }),
            }
        }
        "onGetDynamicSetting" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let key = env
                .params
                .get("Key")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            let item = callback::invoke_dynamic_setting(&ctx, &api, cb_id, key)
                .filter(|item| !item.is_empty());
            write_response(GuestResponse {
                result: item,
                error: String::new(),
            })
        }
        "scheduled" => {
            let handler = env
                .params
                .get("Handler")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            match plugin.on_scheduled(&ctx, &api, handler) {
                Ok(()) => write_response(GuestResponse {
                    result: Some(""),
                    error: String::new(),
                }),
                Err(err) => write_response(GuestResponse::<()> {
                    result: None,
                    error: err,
                }),
            }
        }
        "alarm" => {
            let alarm: PluginAlarm = env
                .params
                .get("Alarm")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            match plugin.on_alarm(&ctx, &api, alarm) {
                Ok(()) => write_response(GuestResponse {
                    result: Some(""),
                    error: String::new(),
                }),
                Err(err) => write_response(GuestResponse::<()> {
                    result: None,
                    error: err,
                }),
            }
        }
        "toastMsgAction" => {
            #[derive(Deserialize)]
            #[serde(rename_all = "PascalCase")]
            struct Dispatch {
                callback_id: String,
                invoke: bool,
                #[serde(flatten)]
                action: crate::types::ToastMsgActionContext,
            }
            let dispatch: Dispatch = match serde_json::from_value(env.params) {
                Ok(dispatch) => dispatch,
                Err(e) => {
                    return write_response(GuestResponse::<()> {
                        result: None,
                        error: format!("invalid toast action payload: {e}"),
                    })
                }
            };
            if let Some(handler) = callback::take_toast_action(&dispatch.callback_id) {
                if dispatch.invoke {
                    handler(&ctx, &api, dispatch.action);
                }
            }
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "windowEvent" => {
            let cb_id = env
                .params
                .get("CallbackID")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let release = env
                .params
                .get("Release")
                .and_then(|v| v.as_bool())
                .unwrap_or(false);
            if release {
                callback::release_window_event(cb_id);
            } else {
                let event: WindowEvent = env
                    .params
                    .get("Event")
                    .cloned()
                    .and_then(|v| serde_json::from_value(v).ok())
                    .unwrap_or_default();
                callback::invoke_window_event(&ctx, &api, cb_id, event);
            }
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "hotkeyEvent" => {
            #[derive(Deserialize)]
            #[serde(rename_all = "PascalCase")]
            struct Params {
                callback_id: String,
                event: crate::types::HotkeyEvent,
            }
            match serde_json::from_value::<Params>(env.params) {
                Ok(params) => {
                    callback::invoke_hotkey(&ctx, &api, &params.callback_id, params.event);
                    write_response(GuestResponse {
                        result: Some(""),
                        error: String::new(),
                    })
                }
                Err(err) => write_response(GuestResponse::<()> {
                    result: None,
                    error: err.to_string(),
                }),
            }
        }
        "onEnterPluginQuery" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            callback::invoke_enter_query(&ctx, &api, cb_id);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onLeavePluginQuery" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            callback::invoke_leave_query(&ctx, &api, cb_id);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onInvokePluginTool" => {
            let arguments = env
                .params
                .get("Arguments")
                .and_then(|v| v.as_object())
                .cloned()
                .unwrap_or_default();
            let option = crate::types::InvokePluginToolHandlerOption { arguments };
            let res = if let Some(cb_id) = env.params.get("CallbackId").and_then(|v| v.as_str()) {
                callback::invoke_plugin_tool(&ctx, &api, cb_id, option).unwrap_or_else(|| {
                    crate::types::InvokePluginToolHandlerResult::err(
                        "EXECUTION_FAILED",
                        "plugin tool callback not found",
                    )
                })
            } else {
                let handler = env
                    .params
                    .get("Handler")
                    .and_then(|v| v.as_str())
                    .unwrap_or_default();
                plugin.on_manifest_tool(&ctx, &api, handler, option)
            };
            write_response(GuestResponse {
                result: Some(res),
                error: String::new(),
            })
        }
        "onExecuteResultAction" => {
            let subject: crate::types::ResultActionContext = env
                .params
                .get("ActionContext")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            if let Some(cb_id) = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .filter(|s| !s.is_empty())
            {
                callback::invoke_result_action(&ctx, &api, cb_id, subject);
            } else {
                let handler = env
                    .params
                    .get("Handler")
                    .and_then(|v| v.as_str())
                    .unwrap_or_default();
                plugin.on_manifest_result_action(&ctx, &api, handler, subject);
            }
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onSubmitResultActionForm" => {
            let subject: crate::types::ResultFormActionContext = env
                .params
                .get("ActionContext")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            if let Some(cb_id) = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .filter(|s| !s.is_empty())
            {
                callback::invoke_result_form_action(&ctx, &api, cb_id, subject);
            } else {
                let handler = env
                    .params
                    .get("Handler")
                    .and_then(|v| v.as_str())
                    .unwrap_or_default();
                plugin.on_manifest_result_form_action(&ctx, &api, handler, subject);
            }
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onDeepLink" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let args: std::collections::HashMap<String, String> = env
                .params
                .get("Arguments")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            callback::invoke_deep_link(&ctx, &api, cb_id, args);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "glance" => write_plugin_result(
            serde_json::from_value(env.params)
                .map_err(|err| err.to_string())
                .and_then(|request| plugin.glance(&ctx, &api, request)),
        ),
        "glanceAction" => write_plugin_result(
            serde_json::from_value(env.params)
                .map_err(|err| err.to_string())
                .and_then(|action| plugin.on_glance_action(&ctx, &api, action)),
        ),
        "onDragOut" => write_plugin_result(
            serde_json::from_value::<CallbackEvent<_>>(env.params)
                .map(|cb| callback::invoke_drag_out(&ctx, &api, &cb.callback_id, cb.event))
                .map_err(|err| err.to_string()),
        ),
        "onAIChatStream" => write_plugin_result(
            serde_json::from_value::<CallbackEvent<_>>(env.params)
                .map(|cb| callback::invoke_chat_stream(&ctx, &api, &cb.callback_id, cb.event))
                .map_err(|err| err.to_string()),
        ),
        "unifiedRefresh" => write_plugin_result(
            serde_json::from_value(env.params["Option"].clone())
                .map_err(|error| error.to_string())
                .and_then(|option| plugin.refresh(&ctx, &api, option)),
        ),
        "getWidgetSnapshots" => {
            let result = serde_json::from_value(env.params["Option"].clone())
                .map_err(|error| error.to_string())
                .and_then(|option| plugin.get_widget_snapshots(&ctx, &api, option));
            match result {
                Ok(value) => write_response(GuestResponse {
                    result: Some(value),
                    error: String::new(),
                }),
                Err(error) => write_response(GuestResponse::<()> {
                    result: None,
                    error,
                }),
            }
        }
        "runWidgetAction" => {
            let result = serde_json::from_value(env.params["Option"].clone())
                .map_err(|error| error.to_string())
                .and_then(|option| plugin.run_widget_action(&ctx, &api, option));
            match result {
                Ok(value) => write_response(GuestResponse {
                    result: Some(value),
                    error: String::new(),
                }),
                Err(error) => write_response(GuestResponse::<()> {
                    result: None,
                    error,
                }),
            }
        }
        "restoreQueryResult" => {
            match dispatch_restore_query_result(plugin, &ctx, &api, &env.params) {
                Ok(res) => {
                    if let Some(row) = &res {
                        callback::bind_row_preview(&ctx, &row.preview.wox_view_id);
                    }
                    write_response(GuestResponse {
                        result: Some(res),
                        error: String::new(),
                    })
                }
                Err(error) => write_response(GuestResponse::<Option<crate::types::QueryResult>> {
                    result: None,
                    error,
                }),
            }
        }
        "onMRURestore" => {
            let res = dispatch_mru_restore(&ctx, &api, &env.params);
            write_response(GuestResponse {
                result: Some(res),
                error: String::new(),
            })
        }
        "woxviewPreviewEvent" => {
            let result_id = env
                .params
                .get("ResultId")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            let document_id = env
                .params
                .get("DocumentID")
                .and_then(|v| v.as_str())
                .unwrap_or_default()
                .to_string();
            let event: WoxViewPreviewEvent = env
                .params
                .get("Event")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            callback::invoke_bound_preview(
                &ctx,
                &api,
                result_id,
                document_id,
                preview_binding,
                event,
            );
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "downloadProgress" => {
            let cb_id = env
                .params
                .get("CallbackID")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let status: crate::types::DownloadStatus = env
                .params
                .get("Status")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            let keep_going = callback::invoke_download_progress(&ctx, &api, cb_id, status);
            write_response(GuestResponse {
                result: Some(serde_json::json!({ "Continue": keep_going })),
                error: String::new(),
            })
        }
        "httpRequestEvent" => {
            let cb_id = env
                .params
                .get("CallbackID")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let event: crate::types::HttpRequestEvent = env
                .params
                .get("Event")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            let keep_going = callback::invoke_http_request_event(&ctx, &api, cb_id, event);
            write_response(GuestResponse {
                result: Some(serde_json::json!({ "Continue": keep_going })),
                error: String::new(),
            })
        }
        "speechEvent" => {
            let cb_id = env
                .params
                .get("CallbackID")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let event: crate::types::SpeechEvent = env
                .params
                .get("Event")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            callback::invoke_speech_event(&ctx, &api, cb_id, event);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "releasePluginPreview" => {
            let document_id = env
                .params
                .get("DocumentID")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            callback::release_plugin_preview(&ctx, document_id, preview_binding);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        "onAudioEvent" => {
            let cb_id = env
                .params
                .get("CallbackId")
                .and_then(|v| v.as_str())
                .unwrap_or_default();
            let event: crate::types::AudioEvent = env
                .params
                .get("Event")
                .cloned()
                .and_then(|v| serde_json::from_value(v).ok())
                .unwrap_or_default();
            callback::invoke_audio_event(&ctx, &api, cb_id, event);
            write_response(GuestResponse {
                result: Some(""),
                error: String::new(),
            })
        }
        other => write_response(GuestResponse::<()> {
            result: None,
            error: format!("unsupported method: {other}"),
        }),
    }
}

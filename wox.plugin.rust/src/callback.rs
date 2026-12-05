use crate::api::{Context, WoxApi};
use crate::types::{
    ActionContext, AudioEvent, HotkeyEvent, DownloadStatus, FormActionContext, InvokePluginToolHandlerOption,
    InvokePluginToolHandlerResult, MRUData, QueryResult, ResultActionContext,
    ResultFormActionContext, WindowEvent, WoxViewPreviewEvent,
};
use std::collections::{HashMap, VecDeque};
use std::sync::Mutex;

pub type ActionHandler = Box<dyn Fn(&Context, &WoxApi, ActionContext) + Send + Sync>;
/// Returns true to ask Core for another cooperative step after the download has completed.
pub type DownloadProgressHandler = Box<dyn Fn(&Context, &WoxApi, DownloadStatus) -> bool + Send + Sync>;
pub type FormActionHandler = Box<dyn Fn(&Context, &WoxApi, FormActionContext) + Send + Sync>;
pub type HotkeyHandler = Box<dyn Fn(&Context, &WoxApi, HotkeyEvent) + Send + Sync>;
pub type UnloadHandler = Box<dyn Fn(&Context, &WoxApi) + Send + Sync>;
pub type SettingChangedHandler = Box<dyn Fn(&Context, &WoxApi, String, String) + Send + Sync>;
pub type MruRestoreHandler = Box<dyn Fn(&Context, &WoxApi, MRUData) -> Option<QueryResult> + Send + Sync>;
pub type WoxViewEventHandler =
    Box<dyn Fn(&Context, &WoxApi, String, String, WoxViewPreviewEvent) + Send + Sync>;
pub type WindowEventHandler = Box<dyn Fn(&Context, &WoxApi, WindowEvent) + Send + Sync>;
pub type QueryLifecycleHandler = Box<dyn Fn(&Context, &WoxApi) + Send + Sync>;
pub type DeepLinkHandler = Box<dyn Fn(&Context, &WoxApi, HashMap<String, String>) + Send + Sync>;
pub type PluginToolHandler = Box<
    dyn Fn(&Context, &WoxApi, InvokePluginToolHandlerOption) -> InvokePluginToolHandlerResult
        + Send
        + Sync,
>;
pub type ResultActionHandler =
    Box<dyn Fn(&Context, &WoxApi, ResultActionContext) + Send + Sync>;
pub type ResultFormActionHandler =
    Box<dyn Fn(&Context, &WoxApi, ResultFormActionContext) + Send + Sync>;
pub type AudioEventHandler = Box<dyn Fn(&Context, &WoxApi, AudioEvent) + Send + Sync>;

const MAX_RETAINED_QUERIES_PER_SESSION: usize = 32;

#[derive(Default)]
struct QueryCallbacks {
    actions: HashMap<String, ActionHandler>,
    form_actions: HashMap<String, FormActionHandler>,
}

#[derive(Default)]
pub struct CallbackRegistry {
    next_id: u64,
    sessions: HashMap<String, VecDeque<(String, QueryCallbacks)>>,
    hotkey_handlers: HashMap<String, HotkeyHandler>,
    unload_handlers: HashMap<String, UnloadHandler>,
    setting_changed_handlers: HashMap<String, SettingChangedHandler>,
    mru_restore_handlers: HashMap<String, MruRestoreHandler>,
    wox_view_handlers: HashMap<String, WoxViewEventHandler>,
    window_event_handlers: HashMap<String, WindowEventHandler>,
    enter_query_handlers: HashMap<String, QueryLifecycleHandler>,
    leave_query_handlers: HashMap<String, QueryLifecycleHandler>,
    download_handlers: HashMap<String, DownloadProgressHandler>,
    deep_link_handlers: HashMap<String, DeepLinkHandler>,
    tool_handlers: HashMap<String, PluginToolHandler>,
    result_action_handlers: HashMap<String, ResultActionHandler>,
    result_form_action_handlers: HashMap<String, ResultFormActionHandler>,
    audio_event_handlers: HashMap<String, AudioEventHandler>,
}

static REGISTRY: Mutex<Option<CallbackRegistry>> = Mutex::new(None);

fn with_registry<R>(f: impl FnOnce(&mut CallbackRegistry) -> R) -> R {
    let mut guard = REGISTRY.lock().unwrap_or_else(|e| e.into_inner());
    let reg = guard.get_or_insert_with(CallbackRegistry::default);
    f(reg)
}

pub fn next_callback_id(prefix: &str) -> String {
    with_registry(|reg| {
        reg.next_id += 1;
        format!("{prefix}_{}", reg.next_id)
    })
}

pub fn register_action(session_id: &str, query_id: &str, action_id: String, handler: ActionHandler) {
    with_registry(|reg| {
        let queue = reg.sessions.entry(session_id.to_string()).or_default();
        if let Some((_, entry)) = queue.iter_mut().find(|(qid, _)| qid == query_id) {
            entry.actions.insert(action_id, handler);
            return;
        }
        if queue.len() >= MAX_RETAINED_QUERIES_PER_SESSION {
            queue.pop_front();
        }
        let mut entry = QueryCallbacks::default();
        entry.actions.insert(action_id, handler);
        queue.push_back((query_id.to_string(), entry));
    });
}

pub fn register_form_action(
    session_id: &str,
    query_id: &str,
    action_id: String,
    handler: FormActionHandler,
) {
    with_registry(|reg| {
        let queue = reg.sessions.entry(session_id.to_string()).or_default();
        if let Some((_, entry)) = queue.iter_mut().find(|(qid, _)| qid == query_id) {
            entry.form_actions.insert(action_id, handler);
            return;
        }
        if queue.len() >= MAX_RETAINED_QUERIES_PER_SESSION {
            queue.pop_front();
        }
        let mut entry = QueryCallbacks::default();
        entry.form_actions.insert(action_id, handler);
        queue.push_back((query_id.to_string(), entry));
    });
}

pub fn release_query_results(session_id: &str, query_id: &str) {
    with_registry(|reg| {
        if let Some(queue) = reg.sessions.get_mut(session_id) {
            queue.retain(|(qid, _)| qid != query_id);
            if queue.is_empty() {
                reg.sessions.remove(session_id);
            }
        }
    });
}

pub fn invoke_action(ctx: &Context, api: &WoxApi, action_id: &str, act_ctx: ActionContext) -> bool {
    // Take or look up across sessions; scoped query_id is preferred when present.
    let handler = with_registry(|reg| {
        for queue in reg.sessions.values_mut() {
            if !ctx.query_id.is_empty() {
                if let Some((_, entry)) = queue.iter_mut().find(|(qid, _)| qid == &ctx.query_id) {
                    if let Some(h) = entry.actions.remove(action_id) {
                        return Some((ctx.session_id.clone(), ctx.query_id.clone(), h));
                    }
                }
            }
            for (qid, entry) in queue.iter_mut().rev() {
                if let Some(h) = entry.actions.remove(action_id) {
                    return Some((ctx.session_id.clone(), qid.clone(), h));
                }
            }
        }
        None
    });

    if let Some((sid, qid, h)) = handler {
        h(ctx, api, act_ctx);
        // Re-insert so the user can invoke the same action multiple times while the result lives.
        register_action(&sid, &qid, action_id.to_string(), h);
        true
    } else {
        false
    }
}

pub fn invoke_form_action(
    ctx: &Context,
    api: &WoxApi,
    action_id: &str,
    act_ctx: FormActionContext,
) -> bool {
    let handler = with_registry(|reg| {
        for queue in reg.sessions.values_mut() {
            for (qid, entry) in queue.iter_mut().rev() {
                if let Some(h) = entry.form_actions.remove(action_id) {
                    return Some((ctx.session_id.clone(), qid.clone(), h));
                }
            }
        }
        None
    });

    if let Some((sid, qid, h)) = handler {
        h(ctx, api, act_ctx);
        register_form_action(&sid, &qid, action_id.to_string(), h);
        true
    } else {
        false
    }
}

pub fn register_hotkey(id: String, handler: HotkeyHandler) {
    with_registry(|reg| reg.hotkey_handlers.insert(id, handler));
}

pub fn invoke_hotkey(ctx: &Context, api: &WoxApi, id: &str, event: HotkeyEvent) {
    let handler = with_registry(|reg| reg.hotkey_handlers.remove(id));
    if let Some(handler) = handler {
        handler(ctx, api, event);
        register_hotkey(id.to_string(), handler);
    }
}

pub fn register_unload(callback_id: String, handler: UnloadHandler) {
    with_registry(|reg| {
        reg.unload_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_unload(ctx: &Context, api: &WoxApi, callback_id: &str) {
    let handler = with_registry(|reg| reg.unload_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api);
    }
}

pub fn register_setting_changed(callback_id: String, handler: SettingChangedHandler) {
    with_registry(|reg| {
        reg.setting_changed_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_setting_changed(ctx: &Context, api: &WoxApi, callback_id: &str, key: String, val: String) {
    let handler = with_registry(|reg| reg.setting_changed_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api, key, val);
        register_setting_changed(callback_id.to_string(), h);
    }
}

pub fn register_mru_restore(callback_id: String, handler: MruRestoreHandler) {
    with_registry(|reg| {
        reg.mru_restore_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_mru_restore(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    data: MRUData,
) -> Option<QueryResult> {
    let handler = with_registry(|reg| reg.mru_restore_handlers.remove(callback_id));
    if let Some(h) = handler {
        let res = h(ctx, api, data);
        register_mru_restore(callback_id.to_string(), h);
        res
    } else {
        None
    }
}

pub fn register_wox_view_event(document_id: String, handler: WoxViewEventHandler) {
    with_registry(|reg| {
        reg.wox_view_handlers.insert(document_id, handler);
    });
}

pub fn invoke_wox_view_event(
    ctx: &Context,
    api: &WoxApi,
    result_id: String,
    document_id: String,
    event: WoxViewPreviewEvent,
) -> bool {
    let handler = with_registry(|reg| reg.wox_view_handlers.remove(&document_id));
    if let Some(h) = handler {
        h(ctx, api, result_id, document_id.clone(), event);
        // Re-insert only if not released during the callback.
        with_registry(|reg| {
            reg.wox_view_handlers.entry(document_id).or_insert(h);
        });
        true
    } else {
        false
    }
}

pub fn release_wox_view_event(document_id: &str) {
    with_registry(|reg| {
        reg.wox_view_handlers.remove(document_id);
    });
}

pub fn register_window_event(callback_id: String, handler: WindowEventHandler) {
    with_registry(|reg| {
        reg.window_event_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_window_event(ctx: &Context, api: &WoxApi, callback_id: &str, event: WindowEvent) -> bool {
    let handler = with_registry(|reg| reg.window_event_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api, event);
        with_registry(|reg| {
            reg.window_event_handlers
                .entry(callback_id.to_string())
                .or_insert(h);
        });
        true
    } else {
        false
    }
}

pub fn release_window_event(callback_id: &str) {
    with_registry(|reg| {
        reg.window_event_handlers.remove(callback_id);
    });
}

pub fn register_enter_query(callback_id: String, handler: QueryLifecycleHandler) {
    with_registry(|reg| {
        reg.enter_query_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_enter_query(ctx: &Context, api: &WoxApi, callback_id: &str) {
    let handler = with_registry(|reg| reg.enter_query_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api);
        register_enter_query(callback_id.to_string(), h);
    }
}

pub fn register_leave_query(callback_id: String, handler: QueryLifecycleHandler) {
    with_registry(|reg| {
        reg.leave_query_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_leave_query(ctx: &Context, api: &WoxApi, callback_id: &str) {
    let handler = with_registry(|reg| reg.leave_query_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api);
        register_leave_query(callback_id.to_string(), h);
    }
}

pub fn register_download_progress(callback_id: String, handler: DownloadProgressHandler) {
    with_registry(|reg| {
        reg.download_handlers.insert(callback_id, handler);
    });
}

pub fn release_download_progress(callback_id: &str) {
    with_registry(|reg| {
        reg.download_handlers.remove(callback_id);
    });
}

/// Runs the handler and keeps it registered until a terminal status is answered with `false`,
/// so a completed download can be post-processed over several calls.
pub fn invoke_download_progress(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    status: DownloadStatus,
) -> bool {
    let handler = with_registry(|reg| reg.download_handlers.remove(callback_id));
    let Some(h) = handler else {
        return false;
    };
    let terminal = status.state.is_terminal();
    let keep_going = h(ctx, api, status);
    if !(terminal && !keep_going) {
        with_registry(|reg| {
            reg.download_handlers
                .entry(callback_id.to_string())
                .or_insert(h);
        });
    }
    keep_going
}

pub fn register_deep_link(callback_id: String, handler: DeepLinkHandler) {
    with_registry(|reg| {
        reg.deep_link_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_deep_link(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    args: HashMap<String, String>,
) {
    let handler = with_registry(|reg| reg.deep_link_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api, args);
        register_deep_link(callback_id.to_string(), h);
    }
}

pub fn register_plugin_tool(callback_id: String, handler: PluginToolHandler) {
    with_registry(|reg| {
        reg.tool_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_plugin_tool(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    option: InvokePluginToolHandlerOption,
) -> Option<InvokePluginToolHandlerResult> {
    let handler = with_registry(|reg| reg.tool_handlers.remove(callback_id));
    if let Some(h) = handler {
        let res = h(ctx, api, option);
        register_plugin_tool(callback_id.to_string(), h);
        Some(res)
    } else {
        None
    }
}

pub fn register_result_action(callback_id: String, handler: ResultActionHandler) {
    with_registry(|reg| {
        reg.result_action_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_result_action(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    subject: ResultActionContext,
) {
    let handler = with_registry(|reg| reg.result_action_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api, subject);
        register_result_action(callback_id.to_string(), h);
    }
}

pub fn register_result_form_action(callback_id: String, handler: ResultFormActionHandler) {
    with_registry(|reg| {
        reg.result_form_action_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_result_form_action(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    subject: ResultFormActionContext,
) {
    let handler = with_registry(|reg| reg.result_form_action_handlers.remove(callback_id));
    if let Some(h) = handler {
        h(ctx, api, subject);
        register_result_form_action(callback_id.to_string(), h);
    }
}

pub fn register_audio_event(callback_id: String, handler: AudioEventHandler) {
    with_registry(|reg| {
        reg.audio_event_handlers.insert(callback_id, handler);
    });
}

pub fn release_audio_event(callback_id: &str) {
    with_registry(|reg| {
        reg.audio_event_handlers.remove(callback_id);
    });
}

pub fn invoke_audio_event(ctx: &Context, api: &WoxApi, callback_id: &str, event: AudioEvent) {
    let handler = with_registry(|reg| reg.audio_event_handlers.remove(callback_id));
    let Some(h) = handler else {
        return;
    };
    let terminal = event.event_type.is_terminal();
    h(ctx, api, event);
    if !terminal {
        with_registry(|reg| {
            reg.audio_event_handlers
                .entry(callback_id.to_string())
                .or_insert(h);
        });
    }
}

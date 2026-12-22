use crate::api::{Context, WoxApi};
use crate::types::{
    ActionContext, AudioEvent, HotkeyEvent, DownloadStatus, FormActionContext, InvokePluginToolHandlerOption,
    InvokePluginToolHandlerResult, MRUData, QueryResult, ResultActionContext,
    ResultFormActionContext, WindowEvent, WoxViewPreviewEvent,
};
use std::collections::{HashMap, VecDeque};
use std::sync::{Arc, Mutex};

type ActionFn = dyn Fn(&Context, &WoxApi, ActionContext) + Send + Sync;
pub(crate) type ToastMsgHandler =
    Arc<dyn Fn(&Context, &WoxApi, crate::types::ToastMsgActionContext) + Send + Sync>;
pub type ActionHandler = Box<ActionFn>;
/// Returns true to ask Core for another cooperative step after the download has completed.
pub type DownloadProgressHandler = Box<dyn Fn(&Context, &WoxApi, DownloadStatus) -> bool + Send + Sync>;
type FormActionFn = dyn Fn(&Context, &WoxApi, FormActionContext) + Send + Sync;
pub type FormActionHandler = Box<FormActionFn>;
pub(crate) type DragOutHandler = Box<dyn Fn(&Context, &WoxApi, crate::DragOutEvent) + Send + Sync>;
pub(crate) type ChatStreamHandler =
    Box<dyn Fn(&Context, &WoxApi, crate::ChatStreamData) + Send + Sync>;
pub type HotkeyHandler = Box<dyn Fn(&Context, &WoxApi, HotkeyEvent) + Send + Sync>;
pub type UnloadHandler = Box<dyn Fn(&Context, &WoxApi) + Send + Sync>;
pub type SettingChangedHandler = Box<dyn Fn(&Context, &WoxApi, String, String) + Send + Sync>;
pub type DynamicSettingHandler =
    Box<dyn Fn(&Context, &WoxApi, String) -> crate::types::PluginSettingDefinitionItem + Send + Sync>;
pub type MruRestoreHandler =
    Box<dyn Fn(&Context, &WoxApi, MRUData) -> Option<QueryResult> + Send + Sync>;
type WoxViewEventFn =
    dyn Fn(&Context, &WoxApi, String, String, WoxViewPreviewEvent) + Send + Sync;
pub type WoxViewEventHandler = Box<WoxViewEventFn>;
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
pub type SpeechEventHandler =
    Box<dyn Fn(&Context, &WoxApi, crate::types::SpeechEvent) + Send + Sync>;
/// Returns `false` to cancel the HTTP request immediately.
pub type HttpRequestEventHandler =
    Box<dyn Fn(&Context, &WoxApi, crate::types::HttpRequestEvent) -> bool + Send + Sync>;

const MAX_RETAINED_QUERIES_PER_SESSION: usize = 32;

// Key by the private binding. Only legacy dispatch needs to search by public action ID.
struct BoundAction<F: ?Sized> {
    public_id: String,
    handler: Arc<F>,
}

type ActionBindings<F> = HashMap<String, BoundAction<F>>;

#[derive(Default)]
struct QueryCallbacks {
    actions: ActionBindings<ActionFn>,
    form_actions: ActionBindings<FormActionFn>,
    previews: HashMap<String, Arc<WoxViewEventFn>>,
}

#[derive(Default)]
pub struct CallbackRegistry {
    next_id: u64,
    toast_handlers: HashMap<String, ToastMsgHandler>,
    sessions: HashMap<String, VecDeque<(String, QueryCallbacks)>>,
    drag_out_handlers: HashMap<String, DragOutHandler>,
    chat_stream_handlers: HashMap<String, ChatStreamHandler>,
    hotkey_handlers: HashMap<String, HotkeyHandler>,
    unload_handlers: HashMap<String, UnloadHandler>,
    setting_changed_handlers: HashMap<String, SettingChangedHandler>,
    dynamic_setting_handlers: HashMap<String, DynamicSettingHandler>,
    mru_restore_handlers: HashMap<String, MruRestoreHandler>,
    // The public builder has no context. Move pending handlers to their owner when publishing.
    wox_view_handlers: HashMap<String, Arc<WoxViewEventFn>>,
    plugin_previews: HashMap<PreviewKey, Arc<WoxViewEventFn>>,
    window_event_handlers: HashMap<String, WindowEventHandler>,
    enter_query_handlers: HashMap<String, QueryLifecycleHandler>,
    leave_query_handlers: HashMap<String, QueryLifecycleHandler>,
    download_handlers: HashMap<String, DownloadProgressHandler>,
    deep_link_handlers: HashMap<String, DeepLinkHandler>,
    tool_handlers: HashMap<String, PluginToolHandler>,
    result_action_handlers: HashMap<String, ResultActionHandler>,
    result_form_action_handlers: HashMap<String, ResultFormActionHandler>,
    audio_event_handlers: HashMap<String, AudioEventHandler>,
    speech_event_handlers: HashMap<String, SpeechEventHandler>,
    http_request_handlers: HashMap<String, HttpRequestEventHandler>,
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

pub(crate) fn register_toast_action(handler: ToastMsgHandler) -> String {
    let id = next_callback_id("toast");
    with_registry(|reg| reg.toast_handlers.insert(id.clone(), handler));
    id
}

// Click, dismissal and failed registration all consume the same one-shot binding.
pub(crate) fn take_toast_action(id: &str) -> Option<ToastMsgHandler> {
    with_registry(|reg| reg.toast_handlers.remove(id))
}

// Keep both action kinds in the same query lifetime, including legacy unscoped callers.
fn with_query_callbacks(
    session_id: &str,
    query_id: &str,
    register: impl FnOnce(&mut QueryCallbacks),
) {
    with_registry(|reg| {
        let queue = reg.sessions.entry(session_id.to_owned()).or_default();
        if let Some((_, entry)) = queue.iter_mut().find(|(qid, _)| qid == query_id) {
            register(entry);
            return;
        }
        if queue.len() >= MAX_RETAINED_QUERIES_PER_SESSION {
            queue.pop_front();
        }
        let mut entry = QueryCallbacks::default();
        register(&mut entry);
        queue.push_back((query_id.to_owned(), entry));
    });
}

pub(crate) fn bind_action(
    session: &str,
    query: &str,
    id: String,
    binding: String,
    handler: ActionHandler,
) {
    with_query_callbacks(session, query, |entry| {
        entry.actions.insert(
            binding,
            BoundAction {
                public_id: id,
                handler: handler.into(),
            },
        );
    });
}

pub fn register_action(session: &str, query: &str, id: String, handler: ActionHandler) {
    let binding = format!("public:{id}");
    bind_action(session, query, id, binding, handler);
}

pub(crate) fn bind_form_action(
    session: &str,
    query: &str,
    id: String,
    binding: String,
    handler: FormActionHandler,
) {
    with_query_callbacks(session, query, |entry| {
        entry.form_actions.insert(
            binding,
            BoundAction {
                public_id: id,
                handler: handler.into(),
            },
        );
    });
}

pub fn register_form_action(session: &str, query: &str, id: String, handler: FormActionHandler) {
    let binding = format!("public:{id}");
    bind_form_action(session, query, id, binding, handler);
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

// Older hosts omit the binding or scope. Dispatch only when the supplied fields identify one handler.
fn find_action<F: ?Sized>(
    ctx: &Context,
    id: &str,
    binding: &str,
    bindings: fn(&QueryCallbacks) -> &ActionBindings<F>,
) -> Option<Arc<F>> {
    with_registry(|reg| {
        let mut found = None;
        for (session, queue) in &reg.sessions {
            if !ctx.session_id.is_empty() && session != &ctx.session_id {
                continue;
            }
            for (query, entry) in queue {
                if !ctx.query_id.is_empty() && query != &ctx.query_id {
                    continue;
                }
                let actions = bindings(entry);
                let matched = if binding.is_empty() {
                    let mut candidates = actions.values().filter(|a| a.public_id == id);
                    let first = candidates.next();
                    if candidates.next().is_some() {
                        return None;
                    }
                    first
                } else {
                    actions.get(binding).filter(|a| a.public_id == id)
                };
                if let Some(action) = matched {
                    if found.is_some() {
                        return None;
                    }
                    found = Some(Arc::clone(&action.handler));
                }
            }
        }
        found
    })
}

pub(crate) fn invoke_bound_action(
    ctx: &Context,
    api: &WoxApi,
    id: &str,
    binding: &str,
    action: ActionContext,
) -> bool {
    let Some(handler) = find_action(ctx, id, binding, |entry| &entry.actions) else {
        return false;
    };
    handler(ctx, api, action);
    true
}

pub fn invoke_action(ctx: &Context, api: &WoxApi, id: &str, action: ActionContext) -> bool {
    invoke_bound_action(ctx, api, id, "", action)
}

pub(crate) fn invoke_bound_form_action(
    ctx: &Context,
    api: &WoxApi,
    id: &str,
    binding: &str,
    action: FormActionContext,
) -> bool {
    let Some(handler) = find_action(ctx, id, binding, |entry| &entry.form_actions) else {
        return false;
    };
    handler(ctx, api, action);
    true
}

pub fn invoke_form_action(
    ctx: &Context,
    api: &WoxApi,
    id: &str,
    action: FormActionContext,
) -> bool {
    invoke_bound_form_action(ctx, api, id, "", action)
}

pub(crate) fn register_drag_out(id: String, handler: DragOutHandler) {
    with_registry(|reg| reg.drag_out_handlers.insert(id, handler));
}

pub(crate) fn invoke_drag_out(ctx: &Context, api: &WoxApi, id: &str, event: crate::DragOutEvent) {
    let handler = with_registry(|reg| reg.drag_out_handlers.remove(id));
    if let Some(handler) = handler {
        handler(ctx, api, event);
        register_drag_out(id.to_owned(), handler);
    }
}

pub(crate) fn register_chat_stream(id: String, handler: ChatStreamHandler) {
    with_registry(|reg| reg.chat_stream_handlers.insert(id, handler));
}

pub(crate) fn invoke_chat_stream(
    ctx: &Context,
    api: &WoxApi,
    id: &str,
    event: crate::ChatStreamData,
) {
    let handler = with_registry(|reg| reg.chat_stream_handlers.remove(id));
    if let Some(handler) = handler {
        let terminal = matches!(
            event.status,
            crate::ChatStreamStatus::Finished | crate::ChatStreamStatus::Error
        );
        handler(ctx, api, event);
        if !terminal {
            register_chat_stream(id.to_owned(), handler);
        }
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
        reg.wox_view_handlers.insert(document_id, handler.into());
    });
}

// Rows share the action lifetime and disappear on query release or bounded queue eviction.
pub(crate) fn bind_row_preview(ctx: &Context, document: &str) {
    if document.is_empty() {
        return;
    }
    let handler = with_registry(|reg| reg.wox_view_handlers.remove(document));
    if let Some(handler) = handler {
        with_query_callbacks(&ctx.session_id, &ctx.query_id, |entry| {
            entry.previews.insert(document.to_owned(), handler);
        });
    }
}

type PreviewKey = (String, String, String, u64);

fn preview_key(ctx: &Context, document: &str, binding: u64) -> PreviewKey {
    (
        ctx.session_id.clone(),
        ctx.query_id.clone(),
        document.to_owned(),
        binding,
    )
}

// Plugin previews can outlive their query, including a queued hide after re-entry.
pub(crate) fn bind_plugin_preview(ctx: &Context, document: &str, binding: u64) {
    with_registry(|reg| {
        if let Some(handler) = reg.wox_view_handlers.remove(document) {
            reg.plugin_previews
                .insert(preview_key(ctx, document, binding), handler);
        }
    });
}

pub(crate) fn release_plugin_preview(ctx: &Context, document: &str, binding: u64) {
    with_registry(|reg| {
        reg.plugin_previews
            .remove(&preview_key(ctx, document, binding));
    });
}

pub(crate) fn discard_preview_candidate(binding: u64) {
    if binding != 0 {
        with_registry(|reg| reg.plugin_previews.retain(|key, _| key.3 != binding));
    }
}

pub fn invoke_wox_view_event(
    ctx: &Context,
    api: &WoxApi,
    result_id: String,
    document_id: String,
    event: WoxViewPreviewEvent,
) -> bool {
    invoke_bound_preview(ctx, api, result_id, document_id, 0, event)
}

pub(crate) fn invoke_bound_preview(
    ctx: &Context,
    api: &WoxApi,
    result_id: String,
    document_id: String,
    binding: u64,
    event: WoxViewPreviewEvent,
) -> bool {
    let handler = with_registry(|reg| {
        let scoped = if result_id.starts_with("plugin-preview:") {
            reg.plugin_previews
                .get(&preview_key(ctx, &document_id, binding))
        } else {
            reg.sessions
                .get(&ctx.session_id)
                .and_then(|queue| queue.iter().find(|(id, _)| id == &ctx.query_id))
                .and_then(|(_, entry)| entry.previews.get(&document_id))
        };
        scoped
            .or_else(|| {
                reg.wox_view_handlers
                    .get(&document_id)
                    .filter(|_| binding == 0)
            })
            .cloned()
    });
    if let Some(handler) = handler {
        handler(ctx, api, result_id, document_id, event);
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

pub fn register_dynamic_setting(callback_id: String, handler: DynamicSettingHandler) {
    with_registry(|reg| {
        reg.dynamic_setting_handlers.insert(callback_id, handler);
    });
}

pub fn invoke_dynamic_setting(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    key: String,
) -> Option<crate::types::PluginSettingDefinitionItem> {
    let handler = with_registry(|reg| reg.dynamic_setting_handlers.remove(callback_id));
    let h = handler?;
    let item = h(ctx, api, key);
    with_registry(|reg| {
        reg.dynamic_setting_handlers
            .entry(callback_id.to_string())
            .or_insert(h);
    });
    Some(item)
}

pub fn register_http_request_event(callback_id: String, handler: HttpRequestEventHandler) {
    with_registry(|reg| {
        reg.http_request_handlers.insert(callback_id, handler);
    });
}

pub fn release_http_request_event(callback_id: &str) {
    with_registry(|reg| {
        reg.http_request_handlers.remove(callback_id);
    });
}

pub fn invoke_http_request_event(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    event: crate::types::HttpRequestEvent,
) -> bool {
    let handler = with_registry(|reg| reg.http_request_handlers.remove(callback_id));
    let Some(h) = handler else {
        return true;
    };
    let terminal = event.event_type.is_terminal();
    let keep_going = h(ctx, api, event);
    if !terminal && keep_going {
        with_registry(|reg| {
            reg.http_request_handlers
                .entry(callback_id.to_string())
                .or_insert(h);
        });
    }
    keep_going
}

pub fn register_speech_event(callback_id: String, handler: SpeechEventHandler) {
    with_registry(|reg| {
        reg.speech_event_handlers.insert(callback_id, handler);
    });
}

pub fn release_speech_event(callback_id: &str) {
    with_registry(|reg| {
        reg.speech_event_handlers.remove(callback_id);
    });
}

pub fn invoke_speech_event(
    ctx: &Context,
    api: &WoxApi,
    callback_id: &str,
    event: crate::types::SpeechEvent,
) {
    let handler = with_registry(|reg| reg.speech_event_handlers.remove(callback_id));
    let Some(h) = handler else {
        return;
    };
    let terminal = event.event_type.is_terminal();
    h(ctx, api, event);
    if !terminal {
        with_registry(|reg| {
            reg.speech_event_handlers
                .entry(callback_id.to_string())
                .or_insert(h);
        });
    }
}

#[cfg(test)]
mod stream_tests {
    use super::*;
    use crate::{ChatStreamData, ChatStreamStatus};
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    #[test]
    fn stream_handlers_survive_intermediate_events_and_drop_on_terminal_events() {
        let ctx = Context::new("s", "q");
        for terminal in [ChatStreamStatus::Finished, ChatStreamStatus::Error] {
            let id = next_callback_id("stream");
            let calls = Arc::new(AtomicUsize::new(0));
            let count = calls.clone();
            register_chat_stream(
                id.clone(),
                Box::new(move |_, _, _| {
                    count.fetch_add(1, Ordering::Relaxed);
                }),
            );
            for status in [
                ChatStreamStatus::Streaming,
                ChatStreamStatus::Streamed,
                ChatStreamStatus::RunningToolCall,
                terminal,
                terminal,
            ] {
                invoke_chat_stream(
                    &ctx,
                    &WoxApi,
                    &id,
                    ChatStreamData {
                        status,
                        ..Default::default()
                    },
                );
            }
            assert_eq!(calls.load(Ordering::Relaxed), 4);
            assert_eq!(Arc::strong_count(&calls), 1);
        }
    }
}

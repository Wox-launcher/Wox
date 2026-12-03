use crate::abi::call_wox_api;
use crate::callback;
use crate::types::{
    ActionContext, CopyParams, DeleteCacheOption, DeleteCacheResult, FormActionContext,
    GetThemeColorsResult, HttpFetchBatchOption, HttpFetchBatchResult, HttpFetchOption,
    HttpFetchResult, LogLevel, MRUData, OpenUrlOption, OpenUrlResult, PlainQuery, QueryResult,
    QueryResultAction, ReadCacheOption, ReadCacheResult, RefreshQueryParam, SetSettingOption,
    SetSettingResult, ShowToastMsgOption, ShowToastMsgResult, ToolbarMsg, UpdatableResult,
    WoxPreview, WoxViewPreviewEvent, WriteCacheOption, WriteCacheResult,
};
use serde::de::DeserializeOwned;
use serde::Serialize;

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
}

#[derive(Debug, Default, Clone, Copy)]
pub struct WoxApi;

impl WoxApi {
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

    pub fn copy(&self, _ctx: &Context, params: CopyParams) {
        let _: Result<String, _> = self.invoke("Copy", &params);
    }

    pub fn show_toast_msg(&self, _ctx: &Context, option: ShowToastMsgOption) -> ShowToastMsgResult {
        self.invoke("ShowToastMsg", &option)
            .unwrap_or_else(|e| ShowToastMsgResult {
                success: false,
                err_msg: e,
            })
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

    pub fn update_result(&self, _ctx: &Context, result: UpdatableResult) -> bool {
        self.invoke("UpdateResult", &result).unwrap_or(false)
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
        let id = id.into();
        callback::register_action(&ctx.session_id, &ctx.query_id, id.clone(), Box::new(handler));
        QueryResultAction::new(id, name)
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
        let id = id.into();
        callback::register_form_action(&ctx.session_id, &ctx.query_id, id.clone(), Box::new(handler));
        let mut action = QueryResultAction::new(id, name);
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
}

pub mod abi;
pub mod api;
pub mod callback;
pub mod types;

pub use api::{Context, WoxApi};
pub use types::*;

pub type PluginResult<T> = Result<T, String>;

pub trait WoxPlugin: Default + 'static {
    fn init(&mut self, _ctx: &Context, _api: &WoxApi, _params: InitParams) -> PluginResult<()> {
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> PluginResult<QueryResponse>;

    fn on_scheduled(&mut self, _ctx: &Context, _api: &WoxApi, _handler: &str) -> PluginResult<()> {
        Ok(())
    }

    fn on_manifest_tool(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        handler: &str,
        _option: InvokePluginToolHandlerOption,
    ) -> InvokePluginToolHandlerResult {
        InvokePluginToolHandlerResult::err(
            "TOOL_NOT_FOUND",
            format!("unhandled manifest tool handler: {handler}"),
        )
    }
}

#[macro_export]
macro_rules! export_wox_plugin {
    ($plugin_ty:ty) => {
        static mut __WOX_PLUGIN_INSTANCE: Option<$plugin_ty> = None;

        #[no_mangle]
        pub extern "C" fn wox_abi_version() -> u32 {
            $crate::abi::WOX_ABI_VERSION
        }

        #[no_mangle]
        pub extern "C" fn wox_alloc(size: u32) -> u32 {
            $crate::abi::guest_alloc(size)
        }

        #[no_mangle]
        pub extern "C" fn wox_free(ptr: u32, size: u32) {
            $crate::abi::guest_free(ptr, size)
        }

        #[no_mangle]
        pub extern "C" fn wox_handle(req_ptr: u32, req_len: u32) -> u64 {
            unsafe {
                let instance = __WOX_PLUGIN_INSTANCE.get_or_insert_with(Default::default);
                $crate::abi::handle_host_call(instance, req_ptr, req_len)
            }
        }
    };
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn forward_compat_ignores_unknown_fields_and_defaults_missing_ones() {
        let raw = r#"{
            "Id": "q1",
            "SessionId": "s1",
            "Type": "future_query_type",
            "Search": "sunset",
            "BrandNewHostField": {"nested": [1, 2, 3]}
        }"#;
        let q: Query = serde_json::from_str(raw).expect("query must deserialize");
        assert_eq!(q.id, "q1");
        assert_eq!(q.search, "sunset");
        assert_eq!(q.query_type, QueryType::Unknown);
        assert!(q.raw_query.is_empty());
    }

    #[test]
    fn http_fetch_types_preserve_unknown_error_codes_and_builders() {
        let opt = HttpFetchOption::new("https://api.unsplash.com/search/photos")
            .method("GET")
            .header("Authorization", "Client-ID abc")
            .timeout_ms(5000)
            .save_to_cache(true)
            .cache_key("photo-1");
        let json = serde_json::to_string(&opt).unwrap();
        assert!(json.contains("api.unsplash.com"));

        let resp_json = r#"{"Success":false,"ErrCode":"future_rate_limit","UnknownExtra":true}"#;
        let res: HttpFetchResult = serde_json::from_str(resp_json).unwrap();
        assert!(!res.success);
        assert_eq!(res.err_code, HttpFetchErrorCode::Unknown);
        assert_eq!(res.status_code, 0);
    }

    #[test]
    fn callback_registry_prunes_on_release() {
        let ctx = Context::new("sess-1", "query-1");
        let api = WoxApi;
        let action = api.action(&ctx, "Open", |_, _, _| {});
        assert!(callback::invoke_action(
            &ctx,
            &api,
            &action.id,
            ActionContext::default()
        ));
        callback::release_query_results("sess-1", "query-1");
        assert!(!callback::invoke_action(
            &ctx,
            &api,
            &action.id,
            ActionContext::default()
        ));
    }

    #[test]
    fn extended_general_types_and_callbacks_work() {
        let ctx = Context::new("sess-2", "query-2");
        let api = WoxApi;

        let tail = QueryResultTail::image(WoxImage::svg("<svg/>"))
            .with_size(60.0, 22.0)
            .with_tooltip("+1.23%");
        let tail_json = serde_json::to_string(&tail).unwrap();
        assert!(tail_json.contains("\"ImageWidth\":60.0"));
        assert!(tail_json.contains("\"ImageHeight\":22.0"));

        let update = UpdatableResult::new("res-1")
            .with_title("Apple")
            .with_tails(vec![tail]);
        let update_json = serde_json::to_string(&update).unwrap();
        assert!(update_json.contains("\"Id\":\"res-1\""));
        assert!(!update_json.contains("\"SubTitle\""));

        let query = PlainQuery::input("stock detail AAPL");
        assert!(serde_json::to_string(&query).unwrap().contains("stock detail AAPL"));

        let preview = api.wox_view_preview("doc-1", r#"{"version":1}"#, |_, _, _, _, ev| {
            assert_eq!(ev.handler, "period");
        });
        assert_eq!(preview.wox_view_id, "doc-1");
        assert!(callback::invoke_wox_view_event(
            &ctx,
            &api,
            "res-1".to_string(),
            "doc-1".to_string(),
            WoxViewPreviewEvent {
                handler: "period".to_string(),
                ..Default::default()
            }
        ));
        callback::release_wox_view_event("doc-1");
        assert!(!callback::invoke_wox_view_event(
            &ctx,
            &api,
            "res-1".to_string(),
            "doc-1".to_string(),
            WoxViewPreviewEvent::default()
        ));

        let mru_id = callback::next_callback_id("mru");
        callback::register_mru_restore(
            mru_id.clone(),
            Box::new(|_, _, data| Some(QueryResult::new(data.title).with_identity_key("k1"))),
        );
        let restored = callback::invoke_mru_restore(
            &ctx,
            &api,
            &mru_id,
            MRUData {
                title: "AAPL".to_string(),
                ..Default::default()
            },
        )
        .expect("mru result");
        assert_eq!(restored.title, "AAPL");
        assert_eq!(restored.identity_key, "k1");
    }

    #[test]
    fn cache_types_round_trip_serde() {
        let write_opt = WriteCacheOption::new("watchlist_quotes", r#"{"AAPL":210}"#);
        let json = serde_json::to_string(&write_opt).unwrap();
        assert!(json.contains("\"Key\":\"watchlist_quotes\""));
        let decoded_read: ReadCacheResult =
            serde_json::from_str(r#"{"Success":true,"Found":true,"Data":"ok"}"#).unwrap();
        assert!(decoded_read.success && decoded_read.found);
        assert_eq!(decoded_read.data, "ok");
    }
}

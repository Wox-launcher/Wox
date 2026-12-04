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

    fn on_alarm(&mut self, _ctx: &Context, _api: &WoxApi, _alarm: PluginAlarm) -> PluginResult<()> {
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

    #[test]
    fn alarm_sound_and_window_types_round_trip_serde() {
        let alarm_opt = CreateAlarmOption::at("timer:1", 1_700_000_000_000)
            .with_data("tea")
            .persist_across_sessions(true);
        let alarm_json = serde_json::to_string(&alarm_opt).unwrap();
        assert!(alarm_json.contains("\"Name\":\"timer:1\""));
        assert!(alarm_json.contains("\"WhenUnixMs\":1700000000000"));
        assert!(alarm_json.contains("\"PersistAcrossSessions\":true"));

        let sound_json = serde_json::to_string(&PlaySoundOption::new("sounds/chime.wav")).unwrap();
        assert!(sound_json.contains("\"Path\":\"sounds/chime.wav\""));

        let win_opt = CreateWindowOption {
            content: WindowContent::wox_view(r#"{"version":1}"#),
            window: WindowOptions {
                width: Some(128.0),
                height: Some(76.0),
                topmost: Some(true),
                ..Default::default()
            },
        };
        let win_json = serde_json::to_string(&win_opt).unwrap();
        assert!(win_json.contains("\"Type\":\"woxview\""));
        assert!(win_json.contains("\"Topmost\":true"));

        let ctx = Context::new("sess-w", "q-w");
        let api = WoxApi;
        let seen = std::sync::Arc::new(std::sync::atomic::AtomicBool::new(false));
        let seen_clone = seen.clone();
        callback::register_window_event(
            "win_cb_1".to_string(),
            Box::new(move |_, _, ev| {
                if ev.event_type == WindowEventType::Closed {
                    seen_clone.store(true, std::sync::atomic::Ordering::SeqCst);
                }
            }),
        );
        assert!(callback::invoke_window_event(
            &ctx,
            &api,
            "win_cb_1",
            WindowEvent {
                event_type: WindowEventType::Closed,
                window_id: "w1".to_string(),
                ..Default::default()
            }
        ));
        assert!(seen.load(std::sync::atomic::Ordering::SeqCst));
        callback::release_window_event("win_cb_1");
        assert!(!callback::invoke_window_event(
            &ctx,
            &api,
            "win_cb_1",
            WindowEvent::default()
        ));
    }

    #[test]
    fn storage_types_round_trip_serde() {
        let batch = DbExecOption::batch(
            "icons",
            vec![DbStatement::new(
                "INSERT INTO t VALUES (?, ?)",
                vec![serde_json::json!(1), serde_json::json!("a")],
            )],
        );
        let json = serde_json::to_string(&batch).unwrap();
        assert!(json.contains("\"Database\":\"icons\""));
        assert!(json.contains("\"SQL\":\"INSERT INTO t VALUES (?, ?)\""));
        assert!(!json.contains("\"Args\":[]"));

        let rows: DbQueryResult = serde_json::from_str(
            r#"{"Success":true,"Columns":["a"],"Rows":[[1,"x",null]],"Truncated":false}"#,
        )
        .unwrap();
        assert_eq!(rows.rows[0][1], "x");
        let empty: DbQueryResult = serde_json::from_str(r#"{"Success":true,"Rows":null}"#).unwrap();
        assert!(empty.rows.is_empty());

        let start = StartDownloadOption::new("job", "https://example.com/a.tgz", "a.tgz")
            .fallback_url("https://mirror.example.com/a.tgz")
            .integrity("sha512-abc");
        let start_json = serde_json::to_string(&start).unwrap();
        assert!(start_json.contains("\"ID\":\"job\""));
        assert!(start_json.contains("\"FallbackURLs\":[\"https://mirror.example.com/a.tgz\"]"));

        let status: DownloadStatus = serde_json::from_str(
            r#"{"ID":"job","State":"completed","BytesDone":5,"BytesTotal":5,"CacheKey":"a.tgz"}"#,
        )
        .unwrap();
        assert!(status.state.is_terminal());
        let future: DownloadStatus = serde_json::from_str(r#"{"State":"future_state"}"#).unwrap();
        assert_eq!(future.state, DownloadState::Unknown);

        let entry: ReadNextArchiveEntryResult =
            serde_json::from_str(r#"{"Success":true,"EOF":true}"#).unwrap();
        assert!(entry.eof);
    }

    #[test]
    fn download_callback_stays_registered_until_terminal_step_finishes() {
        let ctx = Context::new("s", "q");
        let api = WoxApi;
        let steps = std::sync::Arc::new(std::sync::atomic::AtomicUsize::new(0));
        let counter = steps.clone();
        callback::register_download_progress(
            "dl_test".to_string(),
            Box::new(move |_, _, status| {
                if status.state != DownloadState::Completed {
                    return false;
                }
                // Ask for three post-processing steps, then finish.
                counter.fetch_add(1, std::sync::atomic::Ordering::SeqCst) < 2
            }),
        );
        let mut downloading = DownloadStatus::default();
        downloading.state = DownloadState::Downloading;
        assert!(!callback::invoke_download_progress(&ctx, &api, "dl_test", downloading));

        let mut done = DownloadStatus::default();
        done.state = DownloadState::Completed;
        assert!(callback::invoke_download_progress(&ctx, &api, "dl_test", done.clone()));
        assert!(callback::invoke_download_progress(&ctx, &api, "dl_test", done.clone()));
        // The third step answers false, which releases the handler.
        assert!(!callback::invoke_download_progress(&ctx, &api, "dl_test", done.clone()));
        assert!(!callback::invoke_download_progress(&ctx, &api, "dl_test", done));
        assert_eq!(steps.load(std::sync::atomic::Ordering::SeqCst), 3);
    }

    #[test]
    fn fs_and_open_folder_types_roundtrip() {
        let list_opt = ListDirOption::new("/tmp/projects");
        let list_json = serde_json::to_string(&list_opt).unwrap();
        assert!(list_json.contains("\"Path\":\"/tmp/projects\""));

        let stat_res: StatPathResult =
            serde_json::from_str(r#"{"Success":true,"Exists":true,"Path":"/tmp/projects","IsDir":true,"ModTimeUnix":1700000000}"#).unwrap();
        assert!(stat_res.success);
        assert!(stat_res.exists);
        assert!(stat_res.is_dir);
        assert_eq!(stat_res.mod_time_unix, 1700000000);

        let read_opt = ReadFileOption::new("/tmp/projects/a/.git/logs/HEAD")
            .with_tail_bytes(8192)
            .binary(false);
        let read_json = serde_json::to_string(&read_opt).unwrap();
        assert!(read_json.contains("\"TailBytes\":8192"));
        assert!(!read_json.contains("MaxBytes"));

        let open_opt = OpenFolderOption::with_app("/tmp/projects/a", "vscode");
        let open_json = serde_json::to_string(&open_opt).unwrap();
        assert!(open_json.contains("\"App\":\"vscode\""));
    }
}

pub mod abi;
pub mod api;
pub mod callback;
pub mod setting_page;
pub mod types;

pub use api::{Context, WoxApi};
pub use setting_page::*;
pub use types::*;

pub type PluginResult<T> = Result<T, String>;

pub trait WoxPlugin: Default + 'static {
    fn init(&mut self, _ctx: &Context, _api: &WoxApi, _params: InitParams) -> PluginResult<()> {
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> PluginResult<QueryResponse>;

    /// Return items for the requested manifest IDs without triggering another refresh.
    fn glance(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _request: GlanceRequest,
    ) -> PluginResult<GlanceResponse> {
        Ok(GlanceResponse::default())
    }

    /// Dispatch by stable ID so a click can survive an idle restart.
    fn on_glance_action(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _action: GlanceActionContext,
    ) -> PluginResult<()> {
        Ok(())
    }

    /// Opt in via the unifiedRefresh feature. Do not replay scheduled side effects on retry.
    fn refresh(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _option: RefreshOption,
    ) -> PluginResult<RefreshResult> {
        Err("unified refresh handler is unavailable".into())
    }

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

    fn on_manifest_result_action(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _handler: &str,
        _subject: ResultActionContext,
    ) {
    }

    fn on_manifest_result_form_action(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _handler: &str,
        _subject: ResultFormActionContext,
    ) {
    }

    fn get_widget_snapshots(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _option: GetWidgetSnapshotsOption,
    ) -> PluginResult<GetWidgetSnapshotsResult> {
        Err("Widget handler get_widget_snapshots is unavailable".into())
    }

    fn run_widget_action(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _option: RunWidgetActionOption,
    ) -> PluginResult<RunWidgetActionResult> {
        Err("Widget handler run_widget_action is unavailable".into())
    }

    fn restore_query_result(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        _request: RestoreQueryResultRequest,
    ) -> PluginResult<Option<QueryResult>> {
        Ok(None)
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
    fn keyword_highlights_work_without_argument_slots() {
        let hint: QueryHint =
            serde_json::from_str(r#"{"Highlights":[{"Pattern":"in:","Kind":"keyword"}]}"#).unwrap();
        assert!(hint.elements.is_empty());
        assert_eq!(hint.highlights[0].group, 0);
        let encoded = serde_json::to_value(hint).unwrap();
        assert_eq!(encoded["Highlights"][0]["Kind"], "keyword");
        let plain = serde_json::to_value(QueryHint::default()).unwrap();
        assert!(plain.get("Highlights").is_none());
    }

    #[test]
    fn failed_toast_transport_drops_the_registered_callback() {
        // The native test import returns a null host response before it can deliver a release.
        let owner = std::sync::Arc::new(());
        let weak = std::sync::Arc::downgrade(&owner);
        let option = ShowToastMsgOption::new("Done").with_action(ToastMsgAction::new(
            "Open",
            move |_, _, _| {
                std::hint::black_box(&owner);
            },
        ));
        let shown = WoxApi.show_toast_msg(&Context::default(), option);
        assert!(!shown.success);
        assert!(weak.upgrade().is_none());
    }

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
        let opt = HttpFetchOption::new("https://api.gallery.example/search/photos")
            .method("GET")
            .header("Authorization", "Client-ID abc")
            .timeout_ms(5000)
            .save_to_cache(true)
            .cache_key("photo-1");
        let json = serde_json::to_string(&opt).unwrap();
        assert!(json.contains("api.gallery.example"));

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
    fn callback_dispatch_respects_scope_and_rejects_ambiguous_legacy_calls() {
        let api = WoxApi;
        let first = Context::new("callback-scope-a", "shared-query");
        let second = Context::new("callback-scope-b", "shared-query");
        let id = "shared-open";
        let a = api.action_with_id(&first, id, "Open", |_, _, _| {});
        let b = api.action_with_id(&second, id, "Open", |_, _, _| {});
        let dispatch = |ctx: &Context, binding: &str| {
            callback::invoke_bound_action(ctx, &api, id, binding, ActionContext::default())
        };
        assert!(dispatch(&first, &a.host_callback_id));
        assert!(!dispatch(&second, &a.host_callback_id));
        assert!(!dispatch(
            &Context::new(&first.session_id, "missing"),
            &a.host_callback_id
        ));
        assert!(!dispatch(&Context::new("", ""), ""));
        assert!(dispatch(&second, ""));
        callback::release_query_results(&first.session_id, &first.query_id);
        assert!(!dispatch(&first, &a.host_callback_id));
        assert!(dispatch(&second, &b.host_callback_id));
        callback::release_query_results(&second.session_id, &second.query_id);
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
            .with_title("West")
            .with_tails(vec![tail]);
        let update_json = serde_json::to_string(&update).unwrap();
        assert!(update_json.contains("\"Id\":\"res-1\""));
        assert!(!update_json.contains("\"SubTitle\""));

        let query = PlainQuery::input("meter detail WEST");
        assert!(serde_json::to_string(&query).unwrap().contains("meter detail WEST"));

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
                title: "WEST".to_string(),
                ..Default::default()
            },
        )
        .expect("mru result");
        assert_eq!(restored.title, "WEST");
        assert_eq!(restored.identity_key, "k1");
    }

    #[test]
    fn cache_types_round_trip_serde() {
        let write_opt = WriteCacheOption::new("meter_readings", r#"{"WEST":210}"#);
        let json = serde_json::to_string(&write_opt).unwrap();
        assert!(json.contains("\"Key\":\"meter_readings\""));
        let decoded_read: ReadCacheResult =
            serde_json::from_str(r#"{"Success":true,"Found":true,"Data":"ok"}"#).unwrap();
        assert!(decoded_read.success && decoded_read.found);
        assert_eq!(decoded_read.data, "ok");
    }

    #[test]
    fn alarm_lists_accept_legacy_null_and_preserve_errors() {
        let empty: ListAlarmsResult =
            serde_json::from_str(r#"{"Success":true,"Alarms":null}"#).unwrap();
        assert!(empty.success && empty.alarms.is_empty());
        let denied: ListAlarmsResult =
            serde_json::from_str(r#"{"Alarms":null,"ErrMsg":"denied"}"#).unwrap();
        assert!(!denied.success);
        assert_eq!(denied.err_msg, "denied");
        let listed: ListAlarmsResult =
            serde_json::from_str(r#"{"Success":true,"Alarms":[{"Name":"tea"}]}"#).unwrap();
        assert_eq!(listed.alarms[0].name, "tea");
    }

    #[test]
    fn payload_updates_distinguish_omission_and_clear() {
        let untouched = UpdatableResult::new("row");
        assert!(serde_json::to_value(&untouched)
            .unwrap()
            .get("Payloads")
            .is_none());
        let cleared = untouched.with_payloads(Vec::new());
        assert_eq!(
            serde_json::to_value(cleared).unwrap()["Payloads"],
            serde_json::json!([])
        );
        let old: QueryResult = serde_json::from_str(r#"{"Payloads":null}"#).unwrap();
        assert!(old.payloads.is_empty());
        let row = old.with_payloads(vec![QueryResultPayload::default()]);
        assert_eq!(
            serde_json::to_value(row).unwrap()["Payloads"][0]["Type"],
            "text"
        );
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

        let sound_json = serde_json::to_string(&PlayAudioOption::effect("sounds/chime.wav")).unwrap();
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

        // WriteFileOption omits Data when None (e.g. default), and serializes explicit empty string when Some("")
        let missing_data = WriteFileOption::default();
        let missing_json = serde_json::to_string(&missing_data).unwrap();
        assert!(!missing_json.contains("\"Data\""));
        assert!(!missing_json.contains("\"DataBase64\""));

        let empty_text = WriteFileOption::text("/vault/a.md", "")
            .create_parents(true)
            .with_expected_version("sha256:abc");
        let empty_json = serde_json::to_string(&empty_text).unwrap();
        assert!(empty_json.contains("\"Data\":\"\""));
        assert!(empty_json.contains("\"CreateParents\":true"));
        assert!(empty_json.contains("\"ExpectedVersion\":\"sha256:abc\""));

        let perm_req = FilesystemPermissionRequestOption::new(vec!["/vault".into()], "Edit notes")
            .with_access(FilesystemAccessMode::ReadWrite);
        let perm_json = serde_json::to_string(&perm_req).unwrap();
        assert!(perm_json.contains("\"Access\":\"read_write\""));

        let write_res: WriteFileResult = serde_json::from_str(
            r#"{"Success":false,"Conflict":true,"ErrorCode":"conflict","Version":"sha256:def","ModTimeUnixMilli":1700000000123}"#,
        )
        .unwrap();
        assert!(write_res.conflict);
        assert_eq!(write_res.error_code, Some(FilesystemErrorCode::Conflict));
        assert_eq!(write_res.version, "sha256:def");
        assert_eq!(write_res.mod_time_unix_milli, 1700000000123);

        let del_res: DeletePathResult = serde_json::from_str(
            r#"{"Success":true,"Path":"/vault/a.md","Trashed":true}"#,
        )
        .unwrap();
        assert!(del_res.success);
        assert!(del_res.trashed);

        let revoke_opt = RevokeFilesystemPermissionOption::new(vec!["/vault".into()])
            .with_access(FilesystemAccessMode::ReadWrite);
        let revoke_json = serde_json::to_string(&revoke_opt).unwrap();
        assert!(revoke_json.contains("\"Access\":\"read_write\""));

        // Old-Core compatibility guard: requesting ReadWrite against a Core that omits Access must fail with Unsupported
        let old_core_res: FilesystemPermissionRequestResult =
            serde_json::from_str(r#"{"Success":true,"GrantedPaths":["/vault"]}"#).unwrap();
        let guarded = api::finalize_filesystem_permission_result(&perm_req, old_core_res);
        assert!(!guarded.success);
        assert!(guarded.granted_paths.is_empty());
        assert!(guarded.granted_write_paths.is_empty());
        assert_eq!(guarded.denied_paths, vec!["/vault".to_string()]);
        assert_eq!(guarded.error_code, Some(FilesystemErrorCode::Unsupported));
    }

    #[test]
    fn db_scope_data_files_save_file_and_tools_roundtrip() {
        let db_opt = DbExecOption::new("notes", "CREATE TABLE IF NOT EXISTS notes (id TEXT PRIMARY KEY)")
            .scope(DbScope::Data);
        let db_json = serde_json::to_string(&db_opt).unwrap();
        assert!(db_json.contains("\"Scope\":\"data\""));

        let default_db_opt = DbQueryOption::new("cache_db", "SELECT 1");
        let default_db_json = serde_json::to_string(&default_db_opt).unwrap();
        assert!(!default_db_json.contains("\"Scope\""));

        let write_df = WriteDataFileOption::text("attachments/hello.txt", "world");
        let write_df_json = serde_json::to_string(&write_df).unwrap();
        assert!(write_df_json.contains("\"Path\":\"attachments/hello.txt\""));
        assert!(write_df_json.contains("\"Data\":\"world\""));

        let copy_df = CopyFileToDataOption::new("/tmp/source.png", "images/source.png");
        let copy_df_json = serde_json::to_string(&copy_df).unwrap();
        assert!(copy_df_json.contains("\"SourcePath\":\"/tmp/source.png\""));
        assert!(copy_df_json.contains("\"DestPath\":\"images/source.png\""));

        let save_opt = WindowSaveFileOption::new("Export Note", "note.md", "md")
            .with_content("# Hello");
        let save_json = serde_json::to_string(&save_opt).unwrap();
        assert!(save_json.contains("\"DefaultFileName\":\"note.md\""));
        assert!(save_json.contains("\"Content\":\"# Hello\""));

        let tool_desc = PluginToolDescriptor {
            name: "search_notes".to_string(),
            description: "Search notes".to_string(),
            ..Default::default()
        };
        let tool_json = serde_json::to_string(&tool_desc).unwrap();
        assert!(tool_json.contains("\"Name\":\"search_notes\""));

        let action_desc = ResultActionDescriptor {
            id: "save-note".to_string(),
            action_type: QueryResultActionType::Execute,
            name: "Save as Note".to_string(),
            matcher: ResultActionMatcher {
                types: vec![ResultPayloadType::Text],
                ..Default::default()
            },
            ..Default::default()
        };
        let action_json = serde_json::to_string(&action_desc).unwrap();
        assert!(action_json.contains("\"Id\":\"save-note\""));
        assert!(action_json.contains("\"Types\":[\"text\"]"));

        let match_opt = MatchStringsOption::new("nt", vec!["note".to_string(), "other".to_string()]);
        let match_json = serde_json::to_string(&match_opt).unwrap();
        assert!(match_json.contains("\"Query\":\"nt\""));
    }

    #[test]
    fn query_empty_state_wire_contract() {
        let state = QueryEmptyState::new("i18n:none").with_subtitle("Add one");
        let response = QueryResponse::default().with_empty_state(state);
        let value = serde_json::to_value(response).unwrap();
        assert_eq!(value["Results"], serde_json::json!([]));
        assert_eq!(
            value["EmptyState"],
            serde_json::json!({"Title":"i18n:none","SubTitle":"Add one"})
        );
        let decoded: QueryResponse = serde_json::from_value(value).unwrap();
        assert_eq!(decoded.empty_state.unwrap().title, "i18n:none");
        let old: QueryResponse = serde_json::from_str(r#"{"Results":[]}"#).unwrap();
        assert!(serde_json::to_value(old)
            .unwrap()
            .get("EmptyState")
            .is_none());
    }

    #[test]
    fn plugin_preview_and_refinement_metadata_roundtrip() {
        let preview = WoxPreview::wox_view("sound-doc", r#"{"version":1}"#);
        let resp = QueryResponse::from_results(vec![])
            .with_layout(QueryLayout::default().preview_width_ratio(0.42))
            .with_plugin_preview(preview.clone())
            .with_refinements(vec![QueryRefinement::single_select(
                "genre",
                "Genre",
                vec![QueryRefinementOption::new("jazz", "Jazz")
                    .with_keywords(vec!["爵士".to_string()])
                    .with_count(42)],
            )]);
        let resp_json = serde_json::to_string(&resp).unwrap();
        assert!(resp_json.contains("\"PluginPreview\""));
        assert!(resp_json.contains("\"WoxViewID\":\"sound-doc\""));
        assert!(resp_json.contains("\"Keywords\":[\"爵士\"]"));
        assert!(resp_json.contains("\"Count\":42"));

        let update_opt = UpdatePluginPreviewOption::new(preview);
        let update_json = serde_json::to_string(&update_opt).unwrap();
        assert!(update_json.contains("\"Preview\""));

        let data_opt = UpdatePluginPreviewDataOption::new(
            "sound-doc",
            "signal",
            serde_json::json!({ "pointRadii": [1.0, 2.0] }),
        );
        let data_json = serde_json::to_string(&data_opt).unwrap();
        assert!(data_json.contains("\"WoxViewID\":\"sound-doc\""));
        assert!(data_json.contains("\"WoxViewNodeKey\":\"signal\""));
        assert!(data_json.contains("\"WoxViewData\":{\"pointRadii\":[1.0,2.0]}"));
    }

    #[test]
    fn push_attention_query_hint_and_sort_refinement_roundtrip() {
        let attention = PushAttentionRequest::new("notifications-unread", "GitHub: 3 unread")
            .with_icon(WoxImage::relative_path("images/app.svg"))
            .with_action(AttentionAction::change_query("gh notifications "));
        let att_json = serde_json::to_string(&attention).unwrap();
        assert!(att_json.contains("\"key\":\"notifications-unread\""));
        assert!(att_json.contains("\"title\":\"GitHub: 3 unread\""));
        assert!(att_json.contains("\"action\":{\"type\":\"change_query\",\"query\":\"gh notifications \"}"));

        let pq = PlainQuery::input("gh issues owner/repo#42").with_query_hint(QueryHint::new(vec![
            QueryHintElement::text("command", "gh issues "),
            QueryHintElement::block("issue", "owner/repo#42"),
        ]));
        let pq_json = serde_json::to_string(&pq).unwrap();
        assert!(pq_json.contains("\"QueryHint\":{\"Elements\":[{\"Id\":\"command\",\"Kind\":\"text\",\"Text\":\"gh issues \"}"));
        assert!(pq_json.contains("{\"Id\":\"issue\",\"Kind\":\"block\",\"Value\":\"owner/repo#42\"}"));

        let sort_ref = QueryRefinement::sort("starred_sort", "Sort", vec![]);
        let sort_json = serde_json::to_string(&sort_ref).unwrap();
        assert!(sort_json.contains("\"Type\":\"sort\""));
    }

    #[test]
    fn ambient_audio_option_roundtrip() {
        let opt = PlayAudioOption::ambient_path("sounds/rain/heavy-rain.mp3")
            .with_loop(true)
            .volume(80);
        let raw = serde_json::to_string(&opt).unwrap();
        assert!(raw.contains("\"Kind\":\"ambient\""));
        assert!(raw.contains("\"Loop\":true"));
        assert!(raw.contains("\"Volume\":80"));
        let decoded: PlayAudioOption = serde_json::from_str(&raw).unwrap();
        assert_eq!(decoded.kind, AudioKind::Ambient);
        assert!(decoded.loop_playback);
        assert_eq!(decoded.volume, Some(80));
    }

    #[derive(Default)]
    struct RestorablePlugin;

    impl WoxPlugin for RestorablePlugin {
        fn query(&mut self, _ctx: &Context, _api: &WoxApi, _query: Query) -> PluginResult<QueryResponse> {
            Ok(QueryResponse::default())
        }

        fn restore_query_result(
            &mut self,
            _ctx: &Context,
            _api: &WoxApi,
            request: RestoreQueryResultRequest,
        ) -> PluginResult<Option<QueryResult>> {
            Ok(Some(QueryResult::new(format!("restored:{}:{}", request.identity_key, request.title))))
        }
    }

    #[test]
    fn restore_query_result_and_legacy_mru_dispatch() {
        let ctx = Context::new("sess-mru", "query-mru");
        let api = WoxApi;
        let mut plugin = RestorablePlugin;

        let restore_params = serde_json::json!({
            "Request": { "IdentityKey": "meter:west", "Title": "WEST" }
        });
        let restored = abi::dispatch_restore_query_result(&mut plugin, &ctx, &api, &restore_params)
            .expect("restore_query_result should succeed")
            .expect("restore_query_result should return QueryResult");
        assert_eq!(restored.title, "restored:meter:west:WEST");

        callback::register_mru_restore(
            "mru-cb-1".to_string(),
            Box::new(|_, _, data| Some(QueryResult::new(format!("cb:{}", data.title)))),
        );
        let cb_params = serde_json::json!({
            "CallbackId": "mru-cb-1",
            "MRUData": { "Title": "MSFT" }
        });
        let cb_res = abi::dispatch_mru_restore(&ctx, &api, &cb_params)
            .expect("callback id should invoke registered closure");
        assert_eq!(cb_res.title, "cb:MSFT");
    }

    #[test]
    fn paste_cursor_and_query_hotkey_types_roundtrip() {
        let paste = PasteOption::text("你好世界");
        let paste_json = serde_json::to_value(&paste).unwrap();
        assert_eq!(paste_json["Type"], "text");
        assert_eq!(paste_json["Text"], "你好世界");

        let paste_res: PasteResult =
            serde_json::from_str(r#"{"Success":true,"ErrMsg":""}"#).unwrap();
        assert!(paste_res.success);

        let anchor_json = serde_json::to_value(&WindowAnchor::Cursor).unwrap();
        assert_eq!(anchor_json, "cursor");

        let win_opt = WindowOptions {
            anchor: Some(WindowAnchor::Cursor),
            close_on_blur: Some(true),
            ..Default::default()
        };
        let win_json = serde_json::to_value(&win_opt).unwrap();
        assert_eq!(win_json["Anchor"], "cursor");
        assert_eq!(win_json["CloseOnBlur"], true);

        let list_res: ListQueryHotkeysResult = serde_json::from_str(
            r#"{"Success":true,"Hotkeys":[{"Name":"Popup","Hotkey":"alt+t","Query":"gloss show {wox:selected_text}","IsSilentExecution":true,"Disabled":false}]}"#,
        )
        .unwrap();
        assert!(list_res.success);
        assert_eq!(list_res.hotkeys.len(), 1);
        assert!(list_res.hotkeys[0].is_silent_execution);

        let prompt = PromptQueryHotkeyOption::new("Popup", "gloss show {wox:selected_text}").silent(true);
        let prompt_json = serde_json::to_value(&prompt).unwrap();
        assert_eq!(prompt_json["Name"], "Popup");
        assert_eq!(prompt_json["Query"], "gloss show {wox:selected_text}");
        assert_eq!(prompt_json["IsSilentExecution"], true);

        let kw_res: GetTriggerKeywordsResult =
            serde_json::from_str(r#"{"TriggerKeywords":["gloss","fy"]}"#).unwrap();
        assert_eq!(kw_res.trigger_keywords, vec!["gloss", "fy"]);

        let kw_null: GetTriggerKeywordsResult =
            serde_json::from_str(r#"{"TriggerKeywords":null}"#).unwrap();
        assert!(kw_null.trigger_keywords.is_empty());

        let kw_empty: GetTriggerKeywordsResult = serde_json::from_str(r#"{}"#).unwrap();
        assert!(kw_empty.trigger_keywords.is_empty());

        let reg = RegisterTriggerKeywordOption::new("gh")
            .with_description("Search GitHub")
            .with_icon(WoxImage::emoji("🐙"))
            .with_debounce_ms(0);
        let reg_json = serde_json::to_value(&reg).unwrap();
        assert_eq!(reg_json["Keyword"], "gh");
        assert_eq!(reg_json["Description"], "Search GitHub");
        assert_eq!(reg_json["Icon"]["ImageType"], "emoji");
        assert_eq!(reg_json["Icon"]["ImageData"], "🐙");
        assert_eq!(reg_json["DebounceMs"], 0);
        assert!(reg_json.get("QueryHint").is_none());

        let reg_min = serde_json::to_value(RegisterTriggerKeywordOption::new("g")).unwrap();
        assert_eq!(reg_min, serde_json::json!({"Keyword": "g"}));

        let reg_res: RegisterTriggerKeywordResult =
            serde_json::from_str(r#"{"Success":true}"#).unwrap();
        assert!(reg_res.success);

        let unreg_json = serde_json::to_value(UnregisterTriggerKeywordOption::new("gh")).unwrap();
        assert_eq!(unreg_json, serde_json::json!({"Keyword": "gh"}));

        let unreg_res: UnregisterTriggerKeywordResult =
            serde_json::from_str(r#"{"Success":true}"#).unwrap();
        assert!(unreg_res.success);
    }
}

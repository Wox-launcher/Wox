mod core_api;
use std::sync::atomic::{AtomicU32, Ordering};
use wox_plugin::*;

static SETTING_CHANGES: AtomicU32 = AtomicU32::new(0);

#[derive(Default)]
struct TestFixturePlugin {
    index: Vec<String>,
    cooperative_cancellations: u32,
}

impl WoxPlugin for TestFixturePlugin {
    fn glance(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        request: GlanceRequest,
    ) -> PluginResult<GlanceResponse> {
        Ok(GlanceResponse {
            items: request
                .ids
                .into_iter()
                .map(|id| GlanceItem {
                    id,
                    text: format!("{:?}", request.reason),
                    action: Some(GlanceAction {
                        id: "refresh".into(),
                        ..Default::default()
                    }),
                    ..Default::default()
                })
                .collect(),
        })
    }

    fn on_glance_action(
        &mut self,
        ctx: &Context,
        api: &WoxApi,
        action: GlanceActionContext,
    ) -> PluginResult<()> {
        api.refresh_glance(ctx, &[action.glance_id, action.action_id])
    }

    // Each region represents one shared input. Candidates cannot request another region.
    fn refresh(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        option: RefreshOption,
    ) -> PluginResult<RefreshResult> {
        let mut regions = std::collections::HashSet::new();
        if option.scheduled {
            regions.insert("default");
        }
        for item in &option.widgets {
            if let Some(region) = item.request.settings.get("region") {
                regions.insert(region.as_str());
            }
        }
        let snapshots = option
            .widgets
            .iter()
            .chain(&option.candidates)
            .filter_map(|item| {
                let region = item.request.settings.get("region")?;
                regions.contains(region.as_str()).then(|| WidgetSnapshot {
                    instance_id: item.request.instance_id.clone(),
                    status: Some(WidgetStatus {
                        title: region.clone(),
                        description: Some(format!("{:?} {:?}", item.surface, item.reason)),
                    }),
                    ..Default::default()
                })
            })
            .collect();
        Ok(RefreshResult { snapshots })
    }

    fn get_widget_snapshots(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        option: GetWidgetSnapshotsOption,
    ) -> PluginResult<GetWidgetSnapshotsResult> {
        let snapshots = option
            .instances
            .into_iter()
            .map(|item| WidgetSnapshot {
                instance_id: item.instance_id,
                status: Some(WidgetStatus {
                    title: item.settings.get("region").cloned().unwrap_or_default(),
                    ..Default::default()
                }),
                actions: Some(vec![WidgetAction {
                    id: "open".into(),
                    title: "Open".into(),
                    ..Default::default()
                }]),
                ..Default::default()
            })
            .collect();
        Ok(GetWidgetSnapshotsResult { snapshots })
    }

    fn run_widget_action(
        &mut self,
        _ctx: &Context,
        _api: &WoxApi,
        option: RunWidgetActionOption,
    ) -> PluginResult<RunWidgetActionResult> {
        Ok(RunWidgetActionResult {
            success: option.action_id == "open" && option.widget_id == "region",
        })
    }

    fn init(&mut self, ctx: &Context, api: &WoxApi, params: InitParams) -> PluginResult<()> {
        // The background-enabled benchmark fixture rebuilds an in-memory search index on Init.
        if params.background_allowed {
            self.index = (0..50_000u32)
                .map(|i| format!("item-{:08x}", i.wrapping_mul(2_654_435_761)))
                .collect();
            self.index.sort_unstable();
        }
        api.log(ctx, LogLevel::Info, "test-fixture-wasm initialized");
        api.on_setting_changed(ctx, |_, _, _, _| {
            SETTING_CHANGES.fetch_add(1, Ordering::Relaxed);
        });
        api.on_setting_changed(ctx, |_, _, _, _| {
            SETTING_CHANGES.fetch_add(10, Ordering::Relaxed);
        });
        api.on_hotkey(
            ctx,
            OnHotkeyOption::new(|ctx, api, event| {
                api.log(
                    ctx,
                    LogLevel::Info,
                    format!(
                        "hotkey {} {} {:?}",
                        event.item_id, event.activation_id, event.phase
                    ),
                );
            }),
        );
        Ok(())
    }

    fn on_scheduled(&mut self, ctx: &Context, api: &WoxApi, _: &str) -> PluginResult<()> {
        if api
            .acquire_keep_alive(ctx, AcquireKeepAliveOption::new("Scheduled"))
            .success
        {
            return Err("background task acquired an interactive lease".into());
        }
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> PluginResult<QueryResponse> {
        let search = query.search.trim();
        match search {
            "core-api" => return core_api::query(ctx, api),
            "chat-stream" => return core_api::chat(ctx, api),
            _ => {}
        }

        // Short prefixes model an in-flight guest search that outlasts the next edit.
        let work_ms = match query.command.as_str() {
            "short-prefix" => 24,
            "slow-prefix" | "slow-prefix-debounced" | "cooperative-prefix" => 150,
            _ => 0,
        };
        if work_ms > 0 && search != "item" {
            let cooperative = query.command == "cooperative-prefix";
            if search == "observe-cancel" {
                api.log(ctx, LogLevel::Info, "entering CPU search");
            }
            let started = std::time::Instant::now();
            let mut iterations = 0u32;
            while started.elapsed() < std::time::Duration::from_millis(work_ms) {
                if cooperative && iterations % 256 == 0 && ctx.is_canceled() {
                    self.cooperative_cancellations += 1;
                    return Ok(QueryResponse::default());
                }
                iterations = iterations.wrapping_add(1);
                std::hint::spin_loop();
            }
        }

        if search == "cooperative-cancellations" {
            return Ok(QueryResponse::from_results(vec![QueryResult::new(
                self.cooperative_cancellations.to_string(),
            )]));
        }

        if let Some(mode) = search.strip_prefix("toast ") {
            let mut option = ShowToastMsgOption::new("Finished").title("Fixture");
            if mode != "plain" {
                let action = ToastMsgAction::new("Open", |ctx, api, action| {
                    api.copy(ctx, CopyParams::text(action.context_data["item"].clone()));
                })
                .with_context_data(ContextData::from([("item".into(), mode.into())]));
                option = option.with_action(action);
            }
            let shown = api.show_toast_msg(ctx, option);
            return Ok(QueryResponse::from_results(vec![QueryResult::new(
                if shown.success {
                    "shown".into()
                } else {
                    shown.err_msg
                },
            )]));
        }

        if search == "index-size" {
            return Ok(QueryResponse::from_results(vec![QueryResult::new(
                self.index.len().to_string(),
            )]));
        }

        if search == "lease_and_settings" {
            let alarms = api.list_alarms(ctx);
            let action = api.action_with_id(ctx, "save", "Save", |ctx, api, _| {
                api.acquire_keep_alive(
                    ctx,
                    AcquireKeepAliveOption::new("Indexing").with_key("index"),
                );
                api.set_setting(ctx, SetSettingOption::new("indexing", "true"));
            });
            let title = if alarms.success {
                alarms.alarms.len().to_string()
            } else {
                alarms.err_msg
            };
            let payload = QueryResultPayload {
                text: "index".into(),
                ..Default::default()
            };
            return Ok(QueryResponse::from_results(vec![QueryResult::new(title)
                .with_payloads(vec![payload])
                .with_actions(vec![action])]));
        }

        if search == "open_archive" {
            let opened = api.open_archive(ctx, OpenArchiveOption::new("fixture.zip"));
            let title = if opened.success {
                opened.handle
            } else {
                opened.err_msg
            };
            return Ok(QueryResponse::from_results(vec![QueryResult::new(title)]));
        }

        if search == "row_preview" {
            let preview = api.wox_view_preview("document", "{}", |ctx, api, _, _, _| {
                api.log(ctx, LogLevel::Info, "row event delivered");
            });
            return Ok(QueryResponse::from_results(vec![
                QueryResult::new("row").with_preview(preview)
            ]));
        }

        if search == "row_actions" {
            let rows = ["first", "second"].map(|row| {
                let open = api.action_with_id(ctx, "open", "Open", move |ctx, api, action| {
                    api.copy(ctx, CopyParams::text(format!("{row}:{}", action.action_id)));
                });
                let edit = api.form_action_with_id(ctx, "edit", "Edit", move |ctx, api, form| {
                    api.copy(
                        ctx,
                        CopyParams::text(format!(
                            "{row}:{}:{}",
                            form.action_id, form.values["name"]
                        )),
                    );
                });
                QueryResult::new(row)
                    .with_id(row)
                    .with_actions(vec![open, edit])
            });
            return Ok(QueryResponse::from_results(rows.into()));
        }

        if search == "preview_and_toolbar" {
            let _: String = abi::call_wox_api(
                "ShowToolbarMsg",
                &serde_json::json!({ "Id": "status", "HostSnapshotId": "snapshot" }),
            )?;
            let preview = api.wox_view_preview("document", "{}", |ctx, api, _, _, _| {
                api.log(ctx, LogLevel::Info, "preview event delivered");
            });
            return Ok(QueryResponse::default().with_plugin_preview(preview));
        }

        if search == "resource_callbacks" {
            api.create_window(ctx, CreateWindowOption::default(), |ctx, api, _| {
                api.log(ctx, LogLevel::Info, "window event delivered");
            });
            api.start_download(ctx, StartDownloadOption::default(), |ctx, api, _| {
                api.log(ctx, LogLevel::Info, "download event delivered");
                true
            });
            api.play_audio(
                ctx,
                PlayAudioOption::default(),
                Some(Box::new(|ctx, api, _| {
                    api.log(ctx, LogLevel::Info, "audio event delivered");
                })),
            );
            return Ok(QueryResponse::default());
        }
        if search == "wait_for_stop" {
            api.log(ctx, LogLevel::Info, "wait for stop");
        }

        if search == "setting_changes" {
            let count = SETTING_CHANGES.load(Ordering::Relaxed).to_string();
            return Ok(QueryResponse::from_results(vec![QueryResult::new(count)]));
        }

        if let Some(url) = search.strip_prefix("fetch ") {
            let res = api.http_fetch(ctx, HttpFetchOption::new(url.trim()));
            if query.command == "copy-after-fetch" {
                api.copy(ctx, CopyParams::text("fetch finished"));
            }
            let title = if res.success {
                format!("OK {}: {}", res.status_code, res.body)
            } else {
                format!("ERR {:?}: {}", res.err_code, res.err_msg)
            };
            return Ok(QueryResponse::from_results(vec![QueryResult::new(title)]));
        }

        if let Some(urls_raw) = search.strip_prefix("batch ") {
            let reqs: Vec<HttpFetchOption> = urls_raw
                .split(',')
                .map(|u| u.trim())
                .filter(|u| !u.is_empty())
                .enumerate()
                .map(|(i, u)| {
                    HttpFetchOption::new(u)
                        .save_to_cache(true)
                        .cache_key(format!("batch-{i}"))
                })
                .collect();
            let batch = api.http_fetch_batch(ctx, HttpFetchBatchOption::new(reqs).max_concurrency(4));
            let results = batch
                .results
                .into_iter()
                .map(|r| {
                    if r.success {
                        QueryResult::new(r.cached_file_path)
                    } else {
                        QueryResult::new(format!("ERR {:?}", r.err_code))
                    }
                })
                .collect();
            return Ok(QueryResponse::from_results(results));
        }

        if let Some(path) = search.strip_prefix("fs_read ") {
            let msg = match std::fs::read_to_string(path.trim()) {
                Ok(content) => format!("UNEXPECTED_OK: {}", content.len()),
                Err(err) => format!("FS_DENIED: {err}"),
            };
            return Ok(QueryResponse::from_results(vec![QueryResult::new(msg)]));
        }

        if search == "env_dump" {
            let count = std::env::vars().count();
            return Ok(QueryResponse::from_results(vec![QueryResult::new(format!(
                "ENV_COUNT:{count}"
            ))]));
        }

        if search == "spin" {
            api.log(ctx, LogLevel::Info, "entering spin");
            let mut x: u64 = 0;
            loop {
                x = x.wrapping_add(1);
                std::hint::black_box(x);
            }
        }

        if search == "oom" {
            let mut blocks: Vec<Vec<u8>> = Vec::new();
            for _ in 0..256 {
                blocks.push(vec![1u8; 1024 * 1024]);
            }
            std::hint::black_box(&blocks);
            return Ok(QueryResponse::from_results(vec![QueryResult::new("OOM_NOT_HIT")]));
        }

        if search == "action" {
            let act = api.action(ctx, "Copy Marker", |c, a, _| {
                a.copy(c, CopyParams::text("copied-from-wasm"));
            });
            return Ok(QueryResponse::from_results(vec![
                QueryResult::new("Action Result").with_actions(vec![act]),
            ]));
        }

        if search == "compat" {
            return Ok(QueryResponse::from_results(vec![
                QueryResult::new(format!("compat:{}", query.id))
                    .with_subtitle(format!("type:{:?}", query.query_type)),
            ]));
        }

        Ok(QueryResponse::from_results(vec![QueryResult::new(format!(
            "echo:{search}"
        ))]))
    }
}

export_wox_plugin!(TestFixturePlugin);

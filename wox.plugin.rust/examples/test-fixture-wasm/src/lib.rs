use wox_plugin::*;

#[derive(Default)]
struct TestFixturePlugin;

impl WoxPlugin for TestFixturePlugin {
    fn init(&mut self, ctx: &Context, api: &WoxApi, _params: InitParams) -> PluginResult<()> {
        api.log(ctx, LogLevel::Info, "test-fixture-wasm initialized");
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> PluginResult<QueryResponse> {
        let search = query.search.trim();

        if let Some(url) = search.strip_prefix("fetch ") {
            let res = api.http_fetch(ctx, HttpFetchOption::new(url.trim()));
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

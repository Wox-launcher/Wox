use wox_plugin::*;

const COPY_ICON_SVG: &str = r#"<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="var(--wox-theme-icon-color)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2"/></svg>"#;

#[derive(Clone, Copy)]
struct SampleItem {
    id: &'static str,
    title: &'static str,
    subtitle: &'static str,
    value: &'static str,
}

const SAMPLE_ITEMS: &[SampleItem] = &[
    SampleItem {
        id: "wox-docs",
        title: "Wox Documentation",
        subtitle: "Plugin guides and API reference",
        value: "https://www.woxlauncher.com/development/",
    },
    SampleItem {
        id: "wox-repo",
        title: "Wox GitHub Repository",
        subtitle: "Source code and issue tracker",
        value: "https://github.com/Wox-launcher/Wox",
    },
];

fn find_item(id: &str) -> Option<&'static SampleItem> {
    SAMPLE_ITEMS.iter().find(|item| item.id == id)
}

fn build_result(ctx: &Context, api: &WoxApi, item: &SampleItem) -> QueryResult {
    let copy_value = item.value.to_string();
    let copy_action = api
        .action(ctx, "Copy URL", move |ctx, api, _| {
            api.copy(ctx, CopyParams::text(&copy_value));
        })
        .with_icon(WoxImage::svg(COPY_ICON_SVG))
        .with_default(true);

    QueryResult::new(item.title)
        .with_subtitle(item.subtitle)
        .with_identity_key(item.id)
        .with_restore(QueryResultRestore::new().with_data([("id".into(), item.id.into())].into()))
        .with_payloads(vec![QueryResultPayload {
            payload_type: ResultPayloadType::Url,
            url: item.value.to_string(),
            title: item.title.to_string(),
            ..Default::default()
        }])
        .with_actions(vec![copy_action])
}

#[derive(Default)]
pub struct MyPlugin;

impl WoxPlugin for MyPlugin {
    fn init(&mut self, _ctx: &Context, _api: &WoxApi, _params: InitParams) -> PluginResult<()> {
        Ok(())
    }

    fn query(&mut self, ctx: &Context, api: &WoxApi, query: Query) -> PluginResult<QueryResponse> {
        let needle = query.search.trim().to_lowercase();
        let results: Vec<QueryResult> = SAMPLE_ITEMS
            .iter()
            .filter(|item| {
                needle.is_empty()
                    || item.title.to_lowercase().contains(&needle)
                    || item.subtitle.to_lowercase().contains(&needle)
            })
            .map(|item| build_result(ctx, api, item))
            .collect();

        if results.is_empty() {
            // Non-restorable empty state omits IdentityKey and Restore.
            return Ok(QueryResponse::from_results(vec![
                QueryResult::new("No matching items")
                    .with_subtitle("Try a different search keyword"),
            ]));
        }

        Ok(QueryResponse::from_results(results))
    }

    fn restore_query_result(
        &mut self,
        ctx: &Context,
        api: &WoxApi,
        request: RestoreQueryResultRequest,
    ) -> PluginResult<Option<QueryResult>> {
        let id = request
            .data
            .get("id")
            .map(String::as_str)
            .unwrap_or(request.identity_key.as_str());
        Ok(find_item(id).map(|item| build_result(ctx, api, item)))
    }
}

export_wox_plugin!(MyPlugin);

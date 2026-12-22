use wox_plugin::*;

// Exercise the public SDK through the actual guest import, including null snapshots.
pub fn query(ctx: &Context, api: &WoxApi) -> PluginResult<QueryResponse> {
    let snapshot = api.get_updatable_result(ctx, "row").ok_or("missing row")?;
    let missing = api.get_updatable_result(ctx, "missing").is_none();
    let removed = api.remove_result(
        ctx,
        RemoveResultOption {
            result_id: snapshot.id,
            selected_result_id: "next".into(),
        },
    );
    let listener = api.on_drag_out(ctx, |ctx, api, event| {
        api.log(
            ctx,
            LogLevel::Info,
            format!("drag {} {:?}", event.result_id, event.status),
        );
    });
    let shot = api.screenshot(
        ctx,
        ScreenshotOption {
            auto_confirm: true,
            hide_annotation_toolbar: true,
        },
    );
    let mic = OsPermissionOption {
        permission: OsPermission::Microphone,
        reason: "Record".into(),
    };
    let before = api.get_os_permission_status(ctx, mic.clone());
    let after = api.request_os_permission(ctx, mic);
    let info = api.get_plugin_info(
        ctx,
        GetPluginInfoOption {
            plugin_id: "other".into(),
        },
    );
    let tools = api.list_plugin_tools(
        ctx,
        ListPluginToolsOption {
            plugin_id: info.plugin_id,
        },
    );
    let item = tools.tools.first().ok_or("no tools")?;
    let result = api.invoke_plugin_tool(
        ctx,
        InvokePluginToolOption {
            plugin_id: item.plugin_id.clone(),
            name: item.tool.name.clone(),
            arguments: serde_json::Map::from_iter([("n".into(), 7.into())]),
        },
    );
    let output = result.output.ok_or("no output")?;
    let mut row = QueryResult::new(
        serde_json::json!([
            snapshot.title,
            missing,
            removed.success,
            listener.success,
            shot.screenshot_path,
            before.status,
            after.status,
            info.ready,
            output["value"]
        ])
        .to_string(),
    );
    row.drag_data = snapshot.drag_data;
    Ok(QueryResponse::from_results(vec![row]))
}

pub fn chat(ctx: &Context, api: &WoxApi) -> PluginResult<QueryResponse> {
    api.ai_chat_stream(
        ctx,
        Model {
            name: "demo".into(),
            provider: "test".into(),
            ..Default::default()
        },
        vec![Conversation {
            role: ConversationRole::User,
            text: "hello".into(),
            ..Default::default()
        }],
        ChatOptions {
            thinking_mode: Some(ChatThinkingMode::NonThinking),
            ..Default::default()
        },
        |ctx, api, event| {
            api.log(
                ctx,
                LogLevel::Info,
                format!("{:?} {}", event.status, event.data),
            );
        },
    )?;
    Ok(QueryResponse::default())
}

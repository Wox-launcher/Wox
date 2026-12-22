use serde_json::json;
use wox_plugin::*;

#[test]
fn optional_and_null_core_fields() {
    let tools: ListPluginToolsResult = serde_json::from_value(
        json!({"Tools":null,"Error":{"Code":"PERMISSION_DENIED","Message":"denied"}}),
    )
    .unwrap();
    assert!(tools.tools.is_empty());
    assert_eq!(tools.error.unwrap().code, "PERMISSION_DENIED");
    let stream: ChatStreamData=serde_json::from_value(json!({"Status":"streaming","Conversations":[{"Role":"assistant","Images":null,"SkillRefs":null,"Mentions":null}],"ToolCalls":null})).unwrap();
    assert_eq!(stream.conversations[0].role, ConversationRole::Assistant);
    assert!(stream.tool_calls.is_empty());
    let permission: OsPermissionResult =
        serde_json::from_value(json!({"Status":"future"})).unwrap();
    assert_eq!(permission.status, OsPermissionStatus::Unknown);
}

#[test]
fn host_failures_are_visible_to_plugins() {
    let api = WoxApi;
    let ctx = Context::new("s", "q");
    assert!(api
        .ai_chat_stream(
            &ctx,
            Model::default(),
            vec![],
            ChatOptions::default(),
            |_, _, _| {}
        )
        .is_err());
    assert!(api.refresh_glance(&ctx, &[]).is_err());
    assert!(!api.on_drag_out(&ctx, |_, _, _| {}).success);
    assert!(api.get_updatable_result(&ctx, "missing").is_none());
    assert!(!api.screenshot(&ctx, Default::default()).err_msg.is_empty());
    assert!(api
        .invoke_plugin_tool(&ctx, Default::default())
        .error
        .is_some());
}

use serde_json::json;
use wox_plugin::types::{
    CopyIfUnchangedOption, CopyIfUnchangedStatus, CopyParams, HttpRequestEvent,
    HttpRequestEventType, PluginSettingDefinitionItem, PluginSettingValueSelect,
    PluginSettingValueSelectOption, PluginSettingValueTextBox, ReadFileOption, ReadFileResult,
    SpeakTextOption, SpeechEvent, SpeechEventType, StartHttpRequestOption,
};

#[test]
fn read_file_offset_roundtrip() {
    let opt = ReadFileOption::new("/tmp/a.bin")
        .offset(128)
        .with_max_bytes(64)
        .binary(true);
    let val = serde_json::to_value(&opt).unwrap();
    assert_eq!(val["Offset"], 128);
    assert_eq!(val["MaxBytes"], 64);
    assert_eq!(val["Binary"], true);

    let res: ReadFileResult = serde_json::from_value(json!({
        "Success": true,
        "Size": 256,
        "NextOffset": 192,
        "EOF": false
    }))
    .unwrap();
    assert_eq!(res.next_offset, 192);
    assert!(!res.eof);
}

#[test]
fn dynamic_setting_definition_serialization() {
    let tb = PluginSettingDefinitionItem::textbox(PluginSettingValueTextBox {
        key: "apiKey".into(),
        label: "API Key".into(),
        default_value: "".into(),
        ..Default::default()
    });
    let val = serde_json::to_value(&tb).unwrap();
    assert_eq!(val["Type"], "textbox");
    assert_eq!(val["Value"]["Key"], "apiKey");

    let sel = PluginSettingDefinitionItem::select(PluginSettingValueSelect {
        key: "engine".into(),
        label: "Engine".into(),
        options: vec![PluginSettingValueSelectOption::new("Gloss", "gloss")],
        ..Default::default()
    });
    let sel_val = serde_json::to_value(&sel).unwrap();
    assert_eq!(sel_val["Type"], "select");
    assert_eq!(sel_val["Value"]["Options"][0]["Value"], "gloss");

    assert!(PluginSettingDefinitionItem::empty().is_empty());
    let raw = PluginSettingDefinitionItem::from_raw(json!({"Type": "custom", "Value": {"Key": "k"}}));
    assert_eq!(raw.setting_type, "custom");
}

#[test]
fn http_async_clipboard_and_speech_serialization() {
    let http_opt = StartHttpRequestOption::new("https://example.com/stream")
        .id("req-1")
        .detached(true)
        .timeout_ms(5000);
    let http_val = serde_json::to_value(&http_opt).unwrap();
    assert_eq!(http_val["ID"], "req-1");
    assert_eq!(http_val["Detached"], true);

    let ev: HttpRequestEvent = serde_json::from_value(json!({
        "ID": "req-1",
        "Type": "completed",
        "StatusCode": 200
    }))
    .unwrap();
    assert_eq!(ev.event_type, HttpRequestEventType::Completed);
    assert!(ev.event_type.is_terminal());

    let cb = CopyIfUnchangedOption::new("wox-cb:3", CopyParams::text("translated"));
    let cb_val = serde_json::to_value(&cb).unwrap();
    assert_eq!(cb_val["ExpectedRevision"], "wox-cb:3");
    assert_eq!(cb_val["Content"]["Text"], "translated");
    let st: CopyIfUnchangedStatus = serde_json::from_value(json!("skipped_changed")).unwrap();
    assert_eq!(st, CopyIfUnchangedStatus::SkippedChanged);

    let speak = SpeakTextOption::new("hello")
        .language("en-US")
        .rate(1.25)
        .volume(0.8);
    let speak_val = serde_json::to_value(&speak).unwrap();
    assert_eq!(speak_val["Text"], "hello");
    assert_eq!(speak_val["Language"], "en-US");
    let sev: SpeechEvent = serde_json::from_value(json!({
        "TaskID": "t1",
        "Type": "canceled"
    }))
    .unwrap();
    assert_eq!(sev.event_type, SpeechEventType::Canceled);
    assert!(sev.event_type.is_terminal());
}

#[test]
fn setting_dialog_size_defaults_to_medium() {
    use wox_plugin::{PluginSettingValueWoxView, WoxViewSettingSize};

    let mut entry: PluginSettingValueWoxView =
        serde_json::from_value(json!({"Key":"catalog","Label":"Catalog"})).unwrap();
    assert_eq!(entry.size, WoxViewSettingSize::Medium);
    entry.size = WoxViewSettingSize::Large;
    assert_eq!(serde_json::to_value(entry).unwrap()["Size"], "large");
}

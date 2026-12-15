use serde_json::json;
use wox_plugin::{
    CopyFileToDataOption, CopyFileToDataResult, DataFileEntry, EnsureDataFileOption,
    EnsureDataFileResult, OpenDataFileOption, OpenDataFileResult, ReadDataFileOption,
    ReadDataFileResult, SyncDataFileOption, SyncDataFileResult, WriteDataFileOption,
    WriteDataFileResult,
};

#[test]
fn external_plugin_compatibility_for_data_file_types() {
    // 0.1.3 struct literals MUST still compile without any breaking changes
    let legacy_entry = DataFileEntry {
        path: "doc.txt".into(),
        size: 1,
        mod_time_unix: 1,
    };
    assert_eq!(legacy_entry.path, "doc.txt");

    let legacy_read = ReadDataFileResult {
        success: true,
        found: true,
        data: "hello".into(),
        data_base64: String::new(),
        path: "/tmp/doc.txt".into(),
        size: 5,
        err_msg: String::new(),
    };
    assert!(legacy_read.success);

    let legacy_write = WriteDataFileResult {
        success: true,
        path: "/tmp/doc.txt".into(),
        size: 5,
        err_msg: String::new(),
    };
    assert!(legacy_write.success);

    let legacy_copy = CopyFileToDataResult {
        success: true,
        path: "/tmp/doc.txt".into(),
        size: 5,
        err_msg: String::new(),
    };
    assert!(legacy_copy.success);

    // Builders work without specifying new optional fields
    let read_opt = ReadDataFileOption::new("notes/a.txt").binary(true);
    assert_eq!(read_opt.path, "notes/a.txt");
    assert!(read_opt.binary);

    let write_opt = WriteDataFileOption::text("notes/a.txt", "hello");
    assert!(!write_opt.sync);
    let write_sync_opt = WriteDataFileOption::base64("notes/b.bin", "AQID").with_sync(true);
    assert!(write_sync_opt.sync);

    let copy_opt = CopyFileToDataOption::new("/tmp/src.png", "images/src.png");
    assert!(!copy_opt.sync);

    let ensure_opt = EnsureDataFileOption::new("images/src.png");
    assert_eq!(ensure_opt.path, "images/src.png");

    // Both legacy JSON (without SyncStatus) and new JSON (with SyncStatus) deserialize cleanly
    let read_res: ReadDataFileResult = serde_json::from_value(json!({
        "Success": true,
        "Found": true,
        "Data": "hello",
        "Path": "/tmp/notes/a.txt",
        "Size": 5,
        "SyncStatus": "synced"
    }))
    .expect("deserialize ReadDataFileResult");
    assert!(read_res.success && read_res.found && read_res.data == "hello");

    let ensure_res: EnsureDataFileResult = serde_json::from_value(json!({
        "Success": true,
        "Found": true,
        "Path": "/tmp/notes/a.txt",
        "Size": 5,
        "SyncStatus": "synced"
    }))
    .expect("deserialize EnsureDataFileResult");
    assert!(ensure_res.success && ensure_res.sync_status == "synced");

    let sync_opt = SyncDataFileOption::new("attachments/a.png");
    assert_eq!(sync_opt.path, "attachments/a.png");
    let sync_res: SyncDataFileResult = serde_json::from_value(json!({
        "Success": true,
        "Path": "/tmp/notes/attachments/a.png",
        "Size": 128,
        "SyncStatus": "pending_upload"
    }))
    .expect("deserialize SyncDataFileResult");
    assert!(sync_res.success && sync_res.size == 128 && sync_res.sync_status == "pending_upload");

    let open_opt = OpenDataFileOption::new("attachments/a.png").with_reveal(true);
    assert!(open_opt.reveal && open_opt.path == "attachments/a.png");
    let open_res: OpenDataFileResult = serde_json::from_value(json!({
        "Success": true,
        "Revealed": true
    }))
    .expect("deserialize OpenDataFileResult");
    assert!(open_res.success && open_res.revealed);
}

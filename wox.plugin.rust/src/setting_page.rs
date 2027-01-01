//! Settings dialogs use instance-local factories and document-scoped event handlers.
use crate::{abi::call_wox_api, Context, WoxApi};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::{cell::RefCell, collections::HashMap, rc::Rc};

pub type PageFactory =
    Rc<dyn Fn(&Context, &WoxApi, OpenSettingPageOption) -> OpenSettingPageResult>;
pub type PageHandler = Rc<dyn Fn(&Context, &WoxApi, SettingPageEvent)>;

pub struct RegisterSettingPageOption {
    pub key: String,
    pub on_open: PageFactory,
}

#[derive(Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct OpenSettingPageOption {
    pub key: String,
    #[serde(rename = "DocumentID")]
    pub document_id: String,
}

pub struct OpenSettingPageResult {
    pub data: String,
    pub on_event: PageHandler,
}

#[derive(Deserialize, Debug, PartialEq)]
#[serde(rename_all = "camelCase")]
pub enum SettingPageEventType {
    Ready,
    Input,
    Dispose,
}

#[derive(Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct SettingPageEvent {
    #[serde(rename = "DocumentID")]
    pub document_id: String,
    #[serde(rename = "Type")]
    pub kind: SettingPageEventType,
    #[serde(default)]
    pub key: String,
    #[serde(default)]
    pub sequence: u64,
    #[serde(default)]
    pub handler: String,
    pub args: Option<Vec<Value>>,
}

#[derive(Serialize)]
#[serde(rename_all = "PascalCase")]
pub struct UnregisterSettingPageOption {
    pub key: String,
}

#[derive(Serialize)]
#[serde(rename_all = "PascalCase")]
pub struct UpdateSettingPageOption {
    #[serde(rename = "DocumentID")]
    pub document_id: String,
    /// The initial document uses 1. Increase this for each subsequent snapshot.
    pub sequence: u64,
    pub data: String,
}

#[derive(Deserialize, Default)]
#[serde(default, rename_all = "PascalCase")]
pub struct SettingPageResult {
    pub success: bool,
    pub err_msg: String,
}
pub type RegisterSettingPageResult = SettingPageResult;
pub type UnregisterSettingPageResult = SettingPageResult;
pub type UpdateSettingPageResult = SettingPageResult;

// Wox serializes calls into one WASM instance. Drop borrows before invoking user code.
thread_local! {
    static FACTORIES: RefCell<HashMap<String, PageFactory>> = RefCell::new(HashMap::new());
    static PAGES: RefCell<HashMap<String, PageHandler>> = RefCell::new(HashMap::new());
}

fn request(method: &str, option: &impl Serialize) -> SettingPageResult {
    call_wox_api(method, option).unwrap_or_else(|err_msg| SettingPageResult {
        success: false,
        err_msg,
    })
}

impl WoxApi {
    /// Register a manifest entry once per initialization.
    pub fn register_setting_page(
        &self,
        _ctx: &Context,
        option: RegisterSettingPageOption,
    ) -> RegisterSettingPageResult {
        let result = request("RegisterSettingPage", &json!({"Key":option.key}));
        if result.success {
            FACTORIES.with(|f| f.borrow_mut().insert(option.key, option.on_open));
        }
        result
    }

    /// Unregister future opens. Core releases existing documents independently.
    pub fn unregister_setting_page(
        &self,
        _ctx: &Context,
        option: UnregisterSettingPageOption,
    ) -> UnregisterSettingPageResult {
        let result = request("UnregisterSettingPage", &option);
        if result.success {
            FACTORIES.with(|f| f.borrow_mut().remove(&option.key));
        }
        result
    }

    pub fn update_setting_page(
        &self,
        _ctx: &Context,
        option: UpdateSettingPageOption,
    ) -> UpdateSettingPageResult {
        request("UpdateSettingPage", &option)
    }
}

/// Release the exact document even if the factory was already unregistered.
pub(crate) fn dispatch(
    ctx: &Context,
    api: &WoxApi,
    method: &str,
    mut params: Value,
) -> Result<Value, String> {
    if method == "openSettingPage" {
        let open: OpenSettingPageOption =
            serde_json::from_value(params).map_err(|e| e.to_string())?;
        let factory = FACTORIES
            .with(|f| f.borrow().get(&open.key).cloned())
            .ok_or("unknown setting page")?;
        let id = open.document_id.clone();
        let page = factory(ctx, api, open);
        PAGES.with(|p| p.borrow_mut().insert(id, page.on_event));
        return Ok(json!({"Data":page.data}));
    }
    let release = method == "releaseSettingPage";
    if release {
        params["Type"] = json!("dispose");
    }
    let event: SettingPageEvent = serde_json::from_value(params).map_err(|e| e.to_string())?;
    let callback = PAGES.with(|p| {
        if release {
            p.borrow_mut().remove(&event.document_id)
        } else {
            p.borrow().get(&event.document_id).cloned()
        }
    });
    if let Some(handler) = callback {
        handler(ctx, api, event);
    }
    Ok(json!(""))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn disposing_one_visit_revokes_only_its_callback() {
        let seen = Rc::new(RefCell::new(Vec::new()));
        let events = seen.clone();
        let factory: PageFactory = Rc::new(move |_, _, _| {
            let events = events.clone();
            OpenSettingPageResult {
                data: "initial".into(),
                on_event: Rc::new(move |_, _, e| events.borrow_mut().push((e.document_id, e.kind))),
            }
        });
        FACTORIES.with(|f| f.borrow_mut().insert("catalog".into(), factory));
        let ctx = Context::new("test", "");
        let call = |method, id| {
            dispatch(
                &ctx,
                &WoxApi,
                method,
                json!({"Key":"catalog","DocumentID":id,"Type":"input","Args":[]}),
            )
            .unwrap()
        };
        for id in ["first", "second"] {
            assert_eq!(call("openSettingPage", id)["Data"], "initial");
        }
        call("releaseSettingPage", "first");
        call("settingPageEvent", "first");
        call("settingPageEvent", "second");
        call("releaseSettingPage", "second");
        assert_eq!(
            seen.borrow().as_slice(),
            &[
                ("first".into(), SettingPageEventType::Dispose),
                ("second".into(), SettingPageEventType::Input),
                ("second".into(), SettingPageEventType::Dispose)
            ]
        );
    }
}

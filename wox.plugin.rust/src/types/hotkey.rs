use super::QueryEnv;
use crate::api::{Context, WoxApi};
use crate::callback::HotkeyHandler;
use serde::{Deserialize, Serialize};

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum HotkeyKind {
    NormalCombo,
    DoubleModifier,
    CapsLockCombo,
    PressModifier,
    HoldModifier,
    HoldKey,
    #[default]
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum HotkeyPhase {
    Triggered,
    Started,
    Ended,
    #[default]
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub enum HotkeyEndReason {
    Released,
    Interrupted,
    Disabled,
    BindingChanged,
    Unavailable,
    #[default]
    #[serde(other)]
    Unknown,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct HotkeyEvent {
    pub setting_key: String,
    #[serde(rename = "ItemID")]
    pub item_id: String,
    pub column_key: String,
    pub kind: HotkeyKind,
    pub phase: HotkeyPhase,
    pub hotkey: String,
    #[serde(rename = "ActivationID")]
    pub activation_id: String,
    pub timestamp: i64,
    pub env: Option<QueryEnv>,
    pub end_reason: Option<HotkeyEndReason>,
}

/// Subscribes to the configured plugin hotkeys for this initialization cycle.
#[non_exhaustive]
pub struct OnHotkeyOption {
    pub callback: HotkeyHandler,
}

impl OnHotkeyOption {
    pub fn new<F>(callback: F) -> Self
    where
        F: Fn(&Context, &WoxApi, HotkeyEvent) + Send + Sync + 'static,
    {
        Self {
            callback: Box::new(callback),
        }
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Deserialize, Serialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct OnHotkeyResult {
    pub success: bool,
    pub err_msg: String,
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn decodes_hold_release_and_future_event_kinds() {
        let event: HotkeyEvent = serde_json::from_value(serde_json::json!({
            "SettingKey":"binding", "ItemID":"item", "ColumnKey":"shortcut",
            "Kind":"holdKey", "Phase":"ended", "ActivationID":"press", "EndReason":"bindingChanged"
        }))
        .unwrap();
        assert_eq!(event.kind, HotkeyKind::HoldKey);
        assert_eq!(event.phase, HotkeyPhase::Ended);
        assert_eq!(event.end_reason, Some(HotkeyEndReason::BindingChanged));
        assert_eq!(event.activation_id, "press");
        assert_eq!(event.item_id, "item");
        let future: HotkeyEvent = serde_json::from_str(r#"{"Kind":"future"}"#).unwrap();
        assert_eq!(future.kind, HotkeyKind::Unknown);
    }
}

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PluginAlarm {
    pub name: String,
    pub scheduled_at: i64,
    pub period_ms: i64,
    pub data: String,
    pub missed: bool,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateAlarmOption {
    pub name: String,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub when_unix_ms: i64,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub delay_ms: i64,
    #[serde(skip_serializing_if = "is_zero_i64")]
    pub period_ms: i64,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub data: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub persist_across_sessions: Option<bool>,
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

impl CreateAlarmOption {
    pub fn at(name: impl Into<String>, when_unix_ms: i64) -> Self {
        Self {
            name: name.into(),
            when_unix_ms,
            ..Default::default()
        }
    }

    pub fn after(name: impl Into<String>, delay_ms: i64) -> Self {
        Self {
            name: name.into(),
            delay_ms,
            ..Default::default()
        }
    }

    pub fn repeating(name: impl Into<String>, period_ms: i64) -> Self {
        Self {
            name: name.into(),
            period_ms,
            ..Default::default()
        }
    }

    pub fn with_delay_ms(mut self, delay_ms: i64) -> Self {
        self.delay_ms = delay_ms;
        self
    }

    pub fn with_period_ms(mut self, period_ms: i64) -> Self {
        self.period_ms = period_ms;
        self
    }

    pub fn with_data(mut self, data: impl Into<String>) -> Self {
        self.data = data.into();
        self
    }

    pub fn persist_across_sessions(mut self, persist: bool) -> Self {
        self.persist_across_sessions = Some(persist);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct CreateAlarmResult {
    pub success: bool,
    pub alarm: PluginAlarm,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct ClearAlarmOption {
    pub name: String,
}

impl ClearAlarmOption {
    pub fn new(name: impl Into<String>) -> Self {
        Self { name: name.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ClearAlarmResult {
    pub success: bool,
    pub cleared: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct ClearAllAlarmsOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ClearAllAlarmsResult {
    pub success: bool,
    pub cleared: i64,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct GetAlarmOption {
    pub name: String,
}

impl GetAlarmOption {
    pub fn new(name: impl Into<String>) -> Self {
        Self { name: name.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetAlarmResult {
    pub success: bool,
    pub found: bool,
    pub alarm: Option<PluginAlarm>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct ListAlarmsOption {}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ListAlarmsResult {
    pub success: bool,
    pub alarms: Vec<PluginAlarm>,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "PascalCase")]
pub struct PlaySoundOption {
    pub path: String,
}

impl PlaySoundOption {
    pub fn new(path: impl Into<String>) -> Self {
        Self { path: path.into() }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PlaySoundResult {
    pub success: bool,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct AcquireKeepAliveOption {
    pub reason: String,
    #[serde(skip_serializing_if = "String::is_empty", rename = "LeaseID")]
    pub lease_id: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub key: String,
}

impl AcquireKeepAliveOption {
    pub fn new(reason: impl Into<String>) -> Self {
        Self {
            reason: reason.into(),
            ..Default::default()
        }
    }

    pub fn with_key(mut self, key: impl Into<String>) -> Self {
        self.key = key.into();
        self
    }

    pub fn with_lease_id(mut self, lease_id: impl Into<String>) -> Self {
        self.lease_id = lease_id.into();
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct AcquireKeepAliveResult {
    pub success: bool,
    #[serde(rename = "LeaseID")]
    pub lease_id: String,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReleaseKeepAliveOption {
    #[serde(rename = "LeaseID")]
    pub lease_id: String,
}

impl ReleaseKeepAliveOption {
    pub fn new(lease_id: impl Into<String>) -> Self {
        Self {
            lease_id: lease_id.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ReleaseKeepAliveResult {
    pub success: bool,
    pub err_msg: String,
}

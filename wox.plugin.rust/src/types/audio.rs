use serde::{Deserialize, Serialize};

use super::deserialize_null_default;

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum AudioKind {
    #[default]
    #[serde(rename = "effect")]
    Effect,
    #[serde(rename = "media")]
    Media,
    #[serde(rename = "ambient")]
    Ambient,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum AudioControlAction {
    #[default]
    #[serde(rename = "pause")]
    Pause,
    #[serde(rename = "resume")]
    Resume,
    #[serde(rename = "toggle")]
    Toggle,
    #[serde(rename = "stop")]
    Stop,
    #[serde(rename = "set_volume")]
    SetVolume,
    #[serde(rename = "update_metadata")]
    UpdateMetadata,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum AudioEventType {
    #[default]
    #[serde(rename = "connecting")]
    Connecting,
    #[serde(rename = "playing")]
    Playing,
    #[serde(rename = "paused")]
    Paused,
    #[serde(rename = "stopped")]
    Stopped,
    #[serde(rename = "ended")]
    Ended,
    #[serde(rename = "error")]
    Error,
    #[serde(rename = "spectrum")]
    Spectrum,
    #[serde(rename = "control")]
    Control,
    #[serde(other)]
    Unknown,
}

impl AudioEventType {
    pub fn is_terminal(self) -> bool {
        matches!(self, Self::Stopped | Self::Ended | Self::Error)
    }
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize, Default)]
pub enum AudioControlCommand {
    #[default]
    #[serde(rename = "")]
    None,
    #[serde(rename = "next")]
    Next,
    #[serde(rename = "previous")]
    Previous,
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct AudioMetadata {
    #[serde(skip_serializing_if = "String::is_empty")]
    pub title: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub artist: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub album: String,
    #[serde(rename = "ArtworkURL", skip_serializing_if = "String::is_empty")]
    pub artwork_url: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub artwork_path: String,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub can_next: bool,
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub can_previous: bool,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PlayAudioOption {
    pub kind: AudioKind,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub path: String,
    #[serde(skip_serializing_if = "String::is_empty")]
    pub data_path: String,
    #[serde(rename = "URL", skip_serializing_if = "String::is_empty")]
    pub url: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volume: Option<i32>,
    #[serde(rename = "Loop", skip_serializing_if = "std::ops::Not::not")]
    pub loop_playback: bool,
    #[serde(skip_serializing_if = "is_zero_i32")]
    pub spectrum_bands: i32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub metadata: Option<AudioMetadata>,
}

fn is_zero_i32(v: &i32) -> bool {
    *v == 0
}

impl PlayAudioOption {
    pub fn effect(path: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Effect,
            path: path.into(),
            ..Default::default()
        }
    }

    pub fn media_url(url: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Media,
            url: url.into(),
            ..Default::default()
        }
    }

    pub fn media_path(path: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Media,
            path: path.into(),
            ..Default::default()
        }
    }

    pub fn media_data_path(data_path: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Media,
            data_path: data_path.into(),
            ..Default::default()
        }
    }

    pub fn ambient_path(path: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Ambient,
            path: path.into(),
            ..Default::default()
        }
    }

    pub fn ambient_data_path(data_path: impl Into<String>) -> Self {
        Self {
            kind: AudioKind::Ambient,
            data_path: data_path.into(),
            ..Default::default()
        }
    }

    pub fn volume(mut self, volume: i32) -> Self {
        self.volume = Some(volume);
        self
    }

    pub fn with_loop(mut self, loop_playback: bool) -> Self {
        self.loop_playback = loop_playback;
        self
    }

    pub fn spectrum_bands(mut self, bands: i32) -> Self {
        self.spectrum_bands = bands;
        self
    }

    pub fn metadata(mut self, metadata: AudioMetadata) -> Self {
        self.metadata = Some(metadata);
        self
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct PlayAudioResult {
    pub success: bool,
    #[serde(rename = "SessionID")]
    pub session_id: String,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ControlAudioOption {
    #[serde(rename = "SessionID")]
    pub session_id: String,
    pub action: AudioControlAction,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub volume: Option<i32>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub metadata: Option<AudioMetadata>,
}

impl ControlAudioOption {
    pub fn new(session_id: impl Into<String>, action: AudioControlAction) -> Self {
        Self {
            session_id: session_id.into(),
            action,
            volume: None,
            metadata: None,
        }
    }

    pub fn set_volume(session_id: impl Into<String>, volume: i32) -> Self {
        Self {
            session_id: session_id.into(),
            action: AudioControlAction::SetVolume,
            volume: Some(volume),
            metadata: None,
        }
    }

    pub fn update_metadata(session_id: impl Into<String>, metadata: AudioMetadata) -> Self {
        Self {
            session_id: session_id.into(),
            action: AudioControlAction::UpdateMetadata,
            volume: None,
            metadata: Some(metadata),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ControlAudioResult {
    pub success: bool,
    pub err_msg: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetAudioStateOption {
    #[serde(rename = "SessionID", skip_serializing_if = "String::is_empty")]
    pub session_id: String,
}

impl GetAudioStateOption {
    pub fn session(session_id: impl Into<String>) -> Self {
        Self {
            session_id: session_id.into(),
        }
    }
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct AudioSessionState {
    #[serde(rename = "SessionID")]
    pub session_id: String,
    #[serde(rename = "PluginID")]
    pub plugin_id: String,
    pub state: String,
    pub volume: i32,
    pub position_seconds: f64,
    pub duration_seconds: f64,
    pub metadata: AudioMetadata,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct GetAudioStateResult {
    pub success: bool,
    pub active: bool,
    pub state: AudioSessionState,
    pub err_msg: String,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct AudioEvent {
    #[serde(rename = "SessionID")]
    pub session_id: String,
    #[serde(rename = "Type")]
    pub event_type: AudioEventType,
    pub error: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub spectrum: Vec<f64>,
    pub control: AudioControlCommand,
}

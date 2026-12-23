use super::{deserialize_null_default, WoxImage};
use serde::{Deserialize, Serialize};
use serde_json::Value;

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct Model {
    pub name: String,
    pub provider: String,
    pub provider_alias: String,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ConversationRole {
    System,
    User,
    Assistant,
    Tool,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct Conversation {
    pub id: String,
    pub role: ConversationRole,
    pub text: String,
    pub reasoning: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub images: Vec<WoxImage>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub attachments: Vec<Value>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub skill_refs: Vec<Value>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub mentions: Vec<Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub tool_call_info: Option<Value>,
    pub timestamp: i64,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ChatThinkingMode {
    ProviderDefault,
    Thinking,
    NonThinking,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct LoopPolicy {
    pub max_iterations: i32,
    pub retry_on_failure: bool,
    pub max_retries: i32,
    #[serde(rename = "Timeout")]
    pub timeout_ns: i64,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ChatOptions {
    #[serde(skip_serializing_if = "Option::is_none")]
    pub thinking_mode: Option<ChatThinkingMode>,
    pub loop_policy: LoopPolicy,
}

#[non_exhaustive]
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum ChatStreamStatus {
    Streaming,
    Streamed,
    RunningToolCall,
    Finished,
    Error,
    #[default]
    #[serde(other)]
    Unknown,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(default, rename_all = "PascalCase")]
pub struct ChatStreamData {
    pub status: ChatStreamStatus,
    pub data: String,
    pub reasoning: String,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub tool_calls: Vec<Value>,
    #[serde(deserialize_with = "deserialize_null_default")]
    pub conversations: Vec<Conversation>,
}

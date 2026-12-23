package cloudsync

import (
	"context"
	"encoding/json"
	"strings"
	"wox/database"
)

// Core-owned plugin process preferences use distinct keys so each switch syncs independently.
const (
	PluginBackgroundSettingPrefix = "PluginBackgroundRunning."
	PluginScheduledSettingPrefix  = "PluginScheduledRunning."
)

// PluginProcessSettingID returns the plugin ID carried by a process preference key.
func PluginProcessSettingID(key string) string {
	if id, ok := strings.CutPrefix(key, PluginBackgroundSettingPrefix); ok {
		return id
	}
	if id, ok := strings.CutPrefix(key, PluginScheduledSettingPrefix); ok {
		return id
	}
	return ""
}

const (
	EntityWoxSetting      = "wox_setting"
	EntityPluginSetting   = "plugin_setting"
	EntityInstalledPlugin = "installed_plugin"
	EntityInstalledTheme  = "installed_theme"
	OpUpsert              = "upsert"
	OpDelete              = "delete"

	InstallSyncSourceStore = "store"

	CloudSyncProgressOperationSnapshot = "snapshot"
	CloudSyncProgressOperationPush     = "push"
	CloudSyncProgressOperationPull     = "pull"
	CloudSyncProgressOperationRestore  = "restore"

	CloudSyncHistoryStatusSucceeded             = "succeeded"
	CloudSyncHistoryStatusPartialSucceeded      = "partial_succeeded"
	CloudSyncHistoryStatusFailed                = "failed"
	CloudSyncHistoryStatusSkippedUnsupportedOS  = "skipped_unsupported_os"
	CloudSyncHistoryStatusSkippedHotkeyConflict = "skipped_hotkey_conflict"
	CloudSyncHistoryStatusHotkeyUnavailable     = "hotkey_unavailable"
)

type CloudSyncProgress struct {
	Active     bool   `json:"active"`
	Operation  string `json:"operation,omitempty"`
	EntityType string `json:"entity_type,omitempty"`
	PluginID   string `json:"plugin_id,omitempty"`
	Key        string `json:"key,omitempty"`
	Current    int    `json:"current"`
	Total      int    `json:"total,omitempty"`
}

// CloudSyncHistoryRecord is a local-only summary of one push or pull attempt.
type CloudSyncHistoryRecord struct {
	ID           uint
	Operation    string
	Reason       string
	Status       string
	StartedAt    int64
	FinishedAt   int64
	DurationMs   int64
	ItemCount    int
	EntityCounts map[string]int
	Keys         []CloudSyncRecordKey
	Details      []CloudSyncHistoryRecordDetail
	Error        string
}

// CloudSyncHistoryRecordDetail stores item-level sync outcomes for one history row.
type CloudSyncHistoryRecordDetail struct {
	EntityType string `json:"entity_type"`
	PluginID   string `json:"plugin_id,omitempty"`
	Key        string `json:"key"`
	Op         string `json:"op"`
	Status     string `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
	// SizeBytes counts the serialized wire record, including encrypted data and metadata.
	// Zero means the history predates size tracking.
	SizeBytes int `json:"size_bytes,omitempty"`
}

type CloudSyncEncryptedValue struct {
	KeyVersion int    `json:"key_version"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

type CloudSyncChange struct {
	RecordFormat RecordFormat             `json:"record_format,omitempty"`
	ChangeID     string                   `json:"change_id"`
	EntityType   string                   `json:"entity_type"`
	PluginID     string                   `json:"plugin_id,omitempty"`
	Key          string                   `json:"key"`
	Op           string                   `json:"op"`
	ClientTs     int64                    `json:"client_ts"`
	Value        *CloudSyncEncryptedValue `json:"value,omitempty"`
}

type CloudSyncAppliedChange struct {
	ChangeID string `json:"change_id"`
	Status   string `json:"status"`
	ServerTs int64  `json:"server_ts"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

type CloudSyncPushRequest struct {
	DeviceID string            `json:"device_id"`
	Platform string            `json:"platform"`
	Changes  []CloudSyncChange `json:"changes"`
}

type CloudSyncPushResponse struct {
	ServerTs   int64                    `json:"server_ts"`
	Applied    []CloudSyncAppliedChange `json:"applied"`
	NextCursor string                   `json:"next_cursor"`
}

type CloudSyncPullRequest struct {
	KeyVersion int    `json:"key_version,omitempty"`
	DeviceID   string `json:"device_id"`
	Platform   string `json:"platform"`
	Cursor     string `json:"cursor"`
	Limit      int    `json:"limit"`
}

type CloudSyncRecord struct {
	EntityType string                   `json:"entity_type"`
	PluginID   string                   `json:"plugin_id,omitempty"`
	Key        string                   `json:"key"`
	Op         string                   `json:"op"`
	ServerTs   int64                    `json:"server_ts"`
	ClientTs   int64                    `json:"client_ts"`
	Value      *CloudSyncEncryptedValue `json:"value,omitempty"`
}

type CloudSyncPullResponse struct {
	Records    []CloudSyncRecord `json:"records"`
	NextCursor string            `json:"next_cursor"`
	HasMore    bool              `json:"has_more"`
}

type CloudSyncPluginSnapshotRequest struct {
	DeviceID string `json:"device_id"`
	Platform string `json:"platform"`
	PluginID string `json:"plugin_id"`
	Cursor   string `json:"cursor"`
	Limit    int    `json:"limit"`
}

type CloudSyncPluginBackupSummary struct {
	PluginID     string       `json:"plugin_id"`
	KeyVersion   int          `json:"key_version"`
	RecordFormat RecordFormat `json:"record_format"`
	RecordCount  int          `json:"record_count"`
	UpdatedAt    int64        `json:"updated_at"`
}

type CloudSyncPluginBackupListRequest struct {
	DeviceID string `json:"device_id"`
	Platform string `json:"platform"`
}

type CloudSyncPluginBackupListResponse struct {
	Backups []CloudSyncPluginBackupSummary `json:"backups"`
}

type CloudSyncPluginBackupGetRequest struct {
	DeviceID string `json:"device_id"`
	Platform string `json:"platform"`
	PluginID string `json:"plugin_id"`
}

type CloudSyncPluginBackupGetResponse struct {
	Backup  CloudSyncPluginBackupSummary `json:"backup"`
	Records []CloudSyncRecord            `json:"records"`
}

type CloudSyncPluginBackupDeleteRequest struct {
	DeviceID string `json:"device_id"`
	PluginID string `json:"plugin_id"`
}

type CloudSyncPluginBackupDeleteResponse struct {
	OK      bool `json:"ok"`
	Deleted bool `json:"deleted"`
}

type CloudSyncPluginBackupRestoreResult struct {
	PluginID       string `json:"plugin_id"`
	Applied        int    `json:"applied"`
	SkippedLocal   int    `json:"skipped_local"`
	SkippedSandbox int    `json:"skipped_sandbox"`
}

type CloudSyncRecordKey struct {
	EntityType string `json:"entity_type"`
	PluginID   string `json:"plugin_id"`
	Key        string `json:"key"`
	Op         string `json:"op"`
}

type CloudSyncRecordKeyListRequest struct {
	DeviceID string `json:"device_id"`
	Platform string `json:"platform"`
}

type CloudSyncRecordKeyListResponse struct {
	Keys []CloudSyncRecordKey `json:"keys"`
}

type CloudSyncDevice struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
	LastSeenAt int64  `json:"last_seen_at"`
	RevokedAt  int64  `json:"revoked_at"`
	Current    bool   `json:"current"`
}

type CloudSyncDeviceListRequest struct {
	DeviceID string `json:"device_id"`
}

type CloudSyncDeviceListResponse struct {
	Devices         []CloudSyncDevice `json:"devices"`
	CurrentDeviceID string            `json:"current_device_id"`
	DeviceLimit     *int              `json:"device_limit"`
	DeviceCount     int               `json:"device_count"`
}

type CloudSyncDeviceRevokeRequest struct {
	DeviceID       string `json:"device_id"`
	TargetDeviceID string `json:"target_device_id"`
}

type CloudSyncDeviceRevokeResponse struct {
	OK        bool  `json:"ok"`
	RevokedAt int64 `json:"revoked_at"`
}

type CloudSyncDeviceJoinRequest struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

type CloudSyncDeviceJoinResponse struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
	LastSeenAt int64  `json:"last_seen_at"`
	RevokedAt  int64  `json:"revoked_at"`
	Current    bool   `json:"current"`
}

type CloudSyncDeviceUpdateRequest struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

type CloudSyncDeviceUpdateResponse struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
	LastSeenAt int64  `json:"last_seen_at"`
}

type CloudSyncClient interface {
	Push(ctx context.Context, req CloudSyncPushRequest) (*CloudSyncPushResponse, error)
	Pull(ctx context.Context, req CloudSyncPullRequest) (*CloudSyncPullResponse, error)
	Snapshot(ctx context.Context, req CloudSyncPullRequest) (*CloudSyncPullResponse, error)
	ListRecordKeys(ctx context.Context, req CloudSyncRecordKeyListRequest) (*CloudSyncRecordKeyListResponse, error)
	UpdateDevice(ctx context.Context, req CloudSyncDeviceUpdateRequest) (*CloudSyncDeviceUpdateResponse, error)
}

// CloudSyncPluginSnapshotClient is an optional extension implemented by clients that support per-plugin snapshot pulls.
type CloudSyncPluginSnapshotClient interface {
	PluginSnapshot(ctx context.Context, req CloudSyncPluginSnapshotRequest) (*CloudSyncPullResponse, error)
}

// CloudSyncPluginBackupClient is an optional extension implemented by clients that support daily plugin config backups.
type CloudSyncPluginBackupClient interface {
	ListPluginBackups(ctx context.Context, req CloudSyncPluginBackupListRequest) (*CloudSyncPluginBackupListResponse, error)
	GetPluginBackup(ctx context.Context, req CloudSyncPluginBackupGetRequest) (*CloudSyncPluginBackupGetResponse, error)
	DeletePluginBackup(ctx context.Context, req CloudSyncPluginBackupDeleteRequest) (*CloudSyncPluginBackupDeleteResponse, error)
}

// CloudSyncPluginBackupApplier writes decrypted plugin backup settings locally with full permission/local-only guards.
type CloudSyncPluginBackupApplier interface {
	RestorePluginSettings(ctx context.Context, pluginID string, settings map[string]string) (applied int, skippedLocal int, skippedSandbox int, err error)
}

type CloudSyncKeyClient interface {
	Status(ctx context.Context) (CloudSyncKeyStatus, error)
	InitKey(ctx context.Context, req CloudSyncKeyInitRequest) (*CloudSyncKeyInitResponse, error)
	FetchKey(ctx context.Context, req CloudSyncKeyFetchRequest) (*CloudSyncKeyFetchResponse, error)
	PrepareKeyReset(ctx context.Context) (*CloudSyncKeyResetPrepareResponse, error)
	ResetKey(ctx context.Context, req CloudSyncKeyResetRequest) (*CloudSyncKeyResetResponse, error)
}

type CloudSyncDeviceClient interface {
	ListDevices(ctx context.Context, req CloudSyncDeviceListRequest) (*CloudSyncDeviceListResponse, error)
	UpdateDevice(ctx context.Context, req CloudSyncDeviceUpdateRequest) (*CloudSyncDeviceUpdateResponse, error)
	RevokeDevice(ctx context.Context, req CloudSyncDeviceRevokeRequest) (*CloudSyncDeviceRevokeResponse, error)
	JoinDevice(ctx context.Context, req CloudSyncDeviceJoinRequest) (*CloudSyncDeviceJoinResponse, error)
}

type CloudSyncDeviceProvider interface {
	DeviceID(ctx context.Context) (string, error)
}

type CloudSyncCrypto interface {
	Encrypt(ctx context.Context, plaintext string, aad string) (*CloudSyncEncryptedValue, error)
	Decrypt(ctx context.Context, value CloudSyncEncryptedValue, aad string) (string, error)
}

type CloudSyncApplier interface {
	ApplyWoxSetting(ctx context.Context, key string, op string, rawValue string) error
	ApplyPluginSetting(ctx context.Context, pluginID string, key string, op string, rawValue string) error
	ApplyInstalledPlugin(ctx context.Context, pluginID string, op string, rawValue string) error
	ApplyInstalledTheme(ctx context.Context, themeID string, op string, rawValue string) error
}

// DeferredPluginSettingNotifier delivers plugin setting callbacks after the sync
// mutation lock is released. A Python callback can await set_setting, which runs
// on another goroutine and needs that lock; calling it while the lock is held
// waits until the RPC timeout. pluginID, key, and value identify the record whose
// bookkeeping just succeeded, so an earlier undelivered notice is not sent for a
// different record.
type DeferredPluginSettingNotifier interface {
	DeliverDeferredPluginSettingNotification(ctx context.Context, pluginID string, key string, value string)
}

// SyncedWoxSettingNotifier handles live observers after the sync lock is released.
type SyncedWoxSettingNotifier interface {
	NotifySyncedWoxSetting(key string)
}

// SyncedPluginProcessNotifier reconciles the plugin process after the sync mutation lock is released.
type SyncedPluginProcessNotifier interface {
	RefreshSyncedPluginProcess(ctx context.Context, pluginID string)
}

// CloudSyncSettingReloader lets the sync manager refresh UI-side cached settings
// after remote records have been applied locally.
type CloudSyncSettingReloader interface {
	ReloadSetting(ctx context.Context)
	ReloadSettingPlugins(ctx context.Context)
	ReloadSettingThemes(ctx context.Context)
}

// CloudSyncCurrentThemeApplier applies the current ThemeId after remote setting changes.
type CloudSyncCurrentThemeApplier interface {
	ApplyCurrentTheme(ctx context.Context)
}

// InstalledPluginValue stores enough source data to reproduce a store plugin
// installation on another device.
type InstalledPluginValue struct {
	ID       string          `json:"id"`
	Version  string          `json:"version,omitempty"`
	Source   string          `json:"source,omitempty"`
	Manifest json.RawMessage `json:"manifest,omitempty"`
}

// InstalledThemeValue identifies a store theme. The other device downloads it
// from the theme store. Local themes are not synced.
type InstalledThemeValue struct {
	ID string `json:"id"`
}

type CloudSyncKDF struct {
	Alg         string `json:"alg"`
	Version     int    `json:"version"`
	Salt        string `json:"salt"`
	Iter        int    `json:"iter"`
	MemKiB      int    `json:"mem_kib"`
	Parallelism int    `json:"parallelism"`
	HashLen     int    `json:"hash_len"`
}

type CloudSyncKeyInitRequest struct {
	RecordFormat RecordFormat `json:"record_format,omitempty"`
	DeviceID     string       `json:"device_id"`
	DeviceName   string       `json:"device_name,omitempty"`
	KDF          CloudSyncKDF `json:"kdf"`
	EncryptedDEK string       `json:"encrypted_dek"`
	KeyVersion   int          `json:"key_version"`
}

type CloudSyncKeyInitResponse struct {
	RecordFormat RecordFormat `json:"record_format,omitempty"`
	KeyVersion   int          `json:"key_version"`
	CreatedAt    int64        `json:"created_at"`
}

type CloudSyncKeyFetchRequest struct {
	DeviceID string `json:"device_id"`
}

type CloudSyncKeyFetchResponse struct {
	RecordFormat RecordFormat `json:"record_format,omitempty"`
	KeyVersion   int          `json:"key_version"`
	KDF          CloudSyncKDF `json:"kdf"`
	EncryptedDEK string       `json:"encrypted_dek"`
}

type CloudSyncKeyResetPrepareResponse struct {
	ResetToken string `json:"reset_token"`
	ExpiresAt  int64  `json:"expires_at"`
}

type CloudSyncKeyResetRequest struct {
	ResetToken string `json:"reset_token"`
	Confirm    bool   `json:"confirm"`
}

type CloudSyncKeyResetResponse struct {
	ResetAt        int64 `json:"reset_at"`
	SyncGeneration int   `json:"sync_generation,omitempty"`
}

type CloudSyncOplogStore interface {
	LoadPending(ctx context.Context, limit int) ([]database.Oplog, error)
	MarkSynced(ctx context.Context, ids []uint) error
	MarkPushFailed(ctx context.Context, failures []CloudSyncOplogPushFailure) error
}

type CloudSyncPendingCounter interface {
	CountPending(ctx context.Context) (int, error)
}

// CloudSyncOplogPushFailure stores the next local retry state for one server-rejected oplog.
type CloudSyncOplogPushFailure struct {
	ID          uint
	FailedCount int
	LastError   string
	Discarded   bool
}

type CloudSyncLocalSnapshotter interface {
	EnqueueLocalSnapshot(ctx context.Context) error
	EnqueueMissingLocalSnapshot(ctx context.Context, remoteKeys []CloudSyncRecordKey) error
}

type CloudSyncProgressNotifier interface {
	CloudSyncProgressChanged(ctx context.Context, progress CloudSyncProgress)
}

// CloudSyncHistoryStore persists local sync attempt summaries for diagnostic UI surfaces.
type CloudSyncHistoryStore interface {
	Record(ctx context.Context, record CloudSyncHistoryRecord) error
	ListRecent(ctx context.Context, limit int) ([]CloudSyncHistoryRecord, error)
	Get(ctx context.Context, id uint) (*CloudSyncHistoryRecord, error)
}

type CloudSyncPluginExclusionProvider interface {
	DisabledPluginIDs(ctx context.Context) []string
}

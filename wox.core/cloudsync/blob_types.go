package cloudsync

// BlobPlan identifies the server-resolved blob storage tier.
type BlobPlan string

const (
	BlobPlanPaid         BlobPlan = "paid"
	BlobPlanTrial        BlobPlan = "trial"
	BlobPlanExpiredGrace BlobPlan = "expired_grace"
)

// BlobRetentionClass controls whether a blob reference is permanent or rolling.
type BlobRetentionClass string

const (
	BlobRetentionDurable   BlobRetentionClass = "durable"
	BlobRetentionEphemeral BlobRetentionClass = "ephemeral"
)

// BlobCleanupScope specifies whether cloud blob cleanup targets one plugin or all plugins.
type BlobCleanupScope string

const (
	BlobCleanupScopePlugin BlobCleanupScope = "plugin"
	BlobCleanupScopeAll    BlobCleanupScope = "all"
)

// BlobRefStatus identifies the lifecycle state of a cloud blob reference.
type BlobRefStatus string

const (
	BlobRefStatusProvisional BlobRefStatus = "provisional"
	BlobRefStatusActive      BlobRefStatus = "active"
	BlobRefStatusReleased    BlobRefStatus = "released"
)

// BlobCommitOutcome reports the result of committing an uploaded BlobRef into plugin settings.
type BlobCommitOutcome string

const (
	BlobCommitSucceeded BlobCommitOutcome = "succeeded"
	BlobCommitNotReady  BlobCommitOutcome = "not_ready"
	BlobCommitFailed    BlobCommitOutcome = "failed"
)

// BlobConfirmRefStatus identifies the per-reference final state returned by /v1/blobs/refs/confirm.
type BlobConfirmRefStatus string

const (
	BlobConfirmRefStatusActive      BlobConfirmRefStatus = "active"
	BlobConfirmRefStatusProvisional BlobConfirmRefStatus = "provisional"
	BlobConfirmRefStatusReleased    BlobConfirmRefStatus = "released"
	BlobConfirmRefStatusNotFound    BlobConfirmRefStatus = "not_found"
)

// BlobConfirmRefItem reports the confirmed state of one ref_id.
type BlobConfirmRefItem struct {
	RefID  string               `json:"ref_id"`
	Status BlobConfirmRefStatus `json:"status"`
}

// BlobConfirmRefsResponse is returned by wox-blob POST /v1/blobs/refs/confirm.
type BlobConfirmRefsResponse struct {
	Confirmed int                  `json:"confirmed"`
	Items     []BlobConfirmRefItem `json:"items,omitempty"`
}

// BlobTokenResponse is returned by wox-sync POST /v1/blobs/token.
type BlobTokenResponse struct {
	Token          string   `json:"token"`
	ExpiresAt      int64    `json:"expires_at"`
	BlobBaseURL    string   `json:"blob_base_url"`
	Plan           BlobPlan `json:"plan"`
	SyncGeneration int      `json:"sync_generation"`
	GraceExpiresAt *int64   `json:"grace_expires_at,omitempty"`
}

// BlobRef is the compact reference stored inside synced plugin settings / oplog records.
type BlobRef struct {
	BlobID  string `json:"blob_id"`
	RefID   string `json:"ref_id"`
	RawSize int64  `json:"raw_size"`
}

// BlobUploadResponse is returned by wox-blob PUT /v1/blobs/:blob_id.
type BlobUploadResponse struct {
	BlobID    string        `json:"blob_id"`
	RefID     string        `json:"ref_id"`
	EncSize   int64         `json:"enc_size"`
	QuotaSize int64         `json:"quota_size"`
	RawSize   int64         `json:"raw_size"`
	Status    BlobRefStatus `json:"status"`
}

// BlobDedupAttachResponse is returned by wox-blob POST /v1/blobs/dedup-attach.
type BlobDedupAttachResponse struct {
	Hit        bool          `json:"hit"`
	BlobID     string        `json:"blob_id,omitempty"`
	WrappedDek string        `json:"wrapped_dek,omitempty"`
	KeyVersion int           `json:"key_version,omitempty"`
	EncSize    int64         `json:"enc_size,omitempty"`
	QuotaSize  int64         `json:"quota_size,omitempty"`
	RawSize    int64         `json:"raw_size,omitempty"`
	Status     BlobRefStatus `json:"status,omitempty"`
}

// BlobPluginUsage summarizes cloud blob usage for one source_plugin_id.
type BlobPluginUsage struct {
	SourcePluginID string `json:"source_plugin_id"`
	QuotaBytes     int64  `json:"quota_bytes"`
	RawBytes       int64  `json:"raw_bytes"`
	FileCount      int    `json:"file_count"`
}

// BlobUsageResponse is returned by wox-blob GET /v1/blobs/usage.
type BlobUsageResponse struct {
	QuotaBytes                 int64             `json:"quota_bytes"`
	UsedBytes                  int64             `json:"used_bytes"`
	SoftDeletedBytes           int64             `json:"soft_deleted_bytes"`
	SoftDeleteRetentionSeconds int64             `json:"soft_delete_retention_seconds,omitempty"`
	MaxObjects                 int               `json:"max_objects"`
	UsedObjects                int               `json:"used_objects"`
	MaxRefs                    int               `json:"max_refs"`
	UsedRefs                   int               `json:"used_refs"`
	MinBillingUnitBytes        int64             `json:"min_billing_unit_bytes"`
	Plan                       BlobPlan          `json:"plan"`
	GraceExpiresAt             *int64            `json:"grace_expires_at,omitempty"`
	Plugins                    []BlobPluginUsage `json:"plugins"`
}

// BlobLocalCacheStats reports the bounded local LRU blob cache usage.
type BlobLocalCacheStats struct {
	UsedBytes  int64 `json:"used_bytes"`
	LimitBytes int64 `json:"limit_bytes"`
	FileCount  int   `json:"file_count"`
}

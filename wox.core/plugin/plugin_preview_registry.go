package plugin

import (
	"slices"
	"wox/util"
)

// pluginPreviewRegistry holds installed callbacks independently of query-result eviction.
type pluginPreviewRegistry struct {
	sessions *util.HashMap[string, *pluginPreviewBucket]
}

type pluginPreviewKey struct{ query, owner, document string }
type pluginPreviewBucket struct {
	active *pluginPreviewEntry
	// The UI drains lifecycle events in order. Re-entry may reuse even the same query and document IDs.
	retired map[pluginPreviewKey][]*pluginPreviewEntry
}

type pluginPreviewEntry struct {
	key     pluginPreviewKey
	preview WoxPreview
}

func newPluginPreviewRegistry() *pluginPreviewRegistry {
	return &pluginPreviewRegistry{sessions: util.NewHashMap[string, *pluginPreviewBucket]()}
}

// install keeps the first preview in one plugin context and rejects duplicate candidates.
func (r *pluginPreviewRegistry) install(session, query string, owner *Instance, preview WoxPreview) bool {
	if session == "" || query == "" || owner == nil || owner.Metadata.Id == "" || preview.WoxViewID == "" || preview.PreviewType != WoxPreviewTypeWoxView {
		return false
	}
	if preview.HostCallbacks == nil {
		preview.HostCallbacks, _ = owner.Implementation().(PluginPreviewHost)
	}
	accepted := false
	r.sessions.Compute(session, func(bucket *pluginPreviewBucket, exists bool) (*pluginPreviewBucket, bool) {
		if exists && bucket.active != nil {
			return bucket, true
		}
		// Only accepted previews outlive result eviction. The host performs a nonblocking atomic claim.
		if lifetime, ok := preview.HostCallbacks.(interface{ RetainPluginPreview() bool }); ok && !lifetime.RetainPluginPreview() {
			return bucket, exists
		}
		if !exists {
			bucket = &pluginPreviewBucket{retired: make(map[pluginPreviewKey][]*pluginPreviewEntry)}
		}
		accepted = true
		bucket.active = &pluginPreviewEntry{key: pluginPreviewKey{query, owner.Metadata.Id, preview.WoxViewID}, preview: preview}
		return bucket, true
	})
	return accepted
}

// find validates the originating session and document before dispatching a callback.
func (r *pluginPreviewRegistry) find(session, query, owner, document string, lifecycle bool) (*pluginPreviewEntry, bool) {
	var entry *pluginPreviewEntry
	r.sessions.Compute(session, func(bucket *pluginPreviewBucket, exists bool) (*pluginPreviewBucket, bool) {
		if !exists || document == "" {
			return bucket, exists
		}
		key := pluginPreviewKey{query, owner, document}
		if current := bucket.active; current != nil && current.key == key {
			entry = current
		}
		if retired := bucket.retired[key]; len(retired) > 0 && (lifecycle || entry == nil) {
			entry = retired[0]
		}
		return bucket, true
	})
	return entry, entry != nil
}

// retire detaches the current document immediately while preserving its queued hide callback.
func (r *pluginPreviewRegistry) retire(session, query, owner, document string) bool {
	retired := false
	r.sessions.Compute(session, func(bucket *pluginPreviewBucket, exists bool) (*pluginPreviewBucket, bool) {
		if !exists || bucket.active == nil || document == "" {
			return bucket, exists
		}
		entry := bucket.active
		key := pluginPreviewKey{query, owner, document}
		if entry.key == key {
			bucket.retired[key] = append(bucket.retired[key], entry)
			bucket.active = nil
			retired = true
		}
		return bucket, true
	})
	return retired
}

// release only removes the expected document, so a late hide cannot revoke its replacement.
func (r *pluginPreviewRegistry) release(session, query, owner, document string) *pluginPreviewEntry {
	var removed *pluginPreviewEntry
	r.sessions.Compute(session, func(bucket *pluginPreviewBucket, ok bool) (*pluginPreviewBucket, bool) {
		if !ok || document == "" {
			return bucket, ok
		}
		key := pluginPreviewKey{query, owner, document}
		if retired := bucket.retired[key]; len(retired) > 0 {
			removed = retired[0]
			if len(retired) == 1 {
				delete(bucket.retired, key)
			} else {
				bucket.retired[key] = slices.Delete(retired, 0, 1)
			}
		} else if entry := bucket.active; entry != nil && entry.key == key {
			bucket.active = nil
			removed = entry
		}
		return bucket, bucket.active != nil || len(bucket.retired) > 0
	})
	return removed
}

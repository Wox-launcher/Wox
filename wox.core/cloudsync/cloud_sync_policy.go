package cloudsync

import (
	"strings"
	"time"

	"wox/common"
)

// OplogSyncPolicy describes when a newly written local oplog can be uploaded.
type OplogSyncPolicy struct {
	Delay time.Duration
}

// ResolveOplogSyncPolicy returns the built-in upload policy for a local oplog identity.
func ResolveOplogSyncPolicy(entityType string, entityID string, key string, op string) OplogSyncPolicy {
	if op != OpUpsert {
		return OplogSyncPolicy{}
	}

	if entityType == EntityWoxSetting {
		switch key {
		case "ActionedResults", "QueryHistories":
			return OplogSyncPolicy{Delay: 10 * time.Minute}
		default:
			return OplogSyncPolicy{}
		}
	}

	// Preserve delayed sync for legacy feed item caches.
	if entityType == EntityPluginSetting && entityID == "9575a1fc-d81b-4947-bcce-bd075f118f3e" {
		if strings.HasPrefix(key, "feedItems") {
			return OplogSyncPolicy{Delay: 30 * time.Minute}
		}
	}

	if entityType == EntityPluginSetting && entityID == common.NotesPluginID && strings.HasPrefix(key, "note:") {
		return OplogSyncPolicy{Delay: 5 * time.Second}
	}

	// AI Chat persists a streaming conversation several times per turn; coalesce those
	// writes the same way Notes autosave is coalesced.
	if entityType == EntityPluginSetting && entityID == common.AIChatPluginID && strings.HasPrefix(key, "chat:") {
		return OplogSyncPolicy{Delay: 5 * time.Second}
	}

	return OplogSyncPolicy{}
}

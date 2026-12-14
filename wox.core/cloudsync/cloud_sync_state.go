package cloudsync

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"wox/database"

	"gorm.io/gorm"
)

const cloudSyncStateID = 1

var cloudSyncStateMu sync.Mutex

func LoadCloudSyncState(ctx context.Context) (*database.CloudSyncState, error) {
	cloudSyncStateMu.Lock()
	defer cloudSyncStateMu.Unlock()

	return loadCloudSyncStateLocked(ctx)
}

// loadCloudSyncStateLocked requires cloudSyncStateMu.
func loadCloudSyncStateLocked(ctx context.Context) (*database.CloudSyncState, error) {
	db := database.GetDB()
	if db == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var state database.CloudSyncState
	err := db.First(&state, cloudSyncStateID).Error
	if err == nil {
		return &state, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	state = database.CloudSyncState{ID: cloudSyncStateID}
	if err := db.Create(&state).Error; err != nil {
		return nil, err
	}

	return &state, nil
}

func SaveCloudSyncState(ctx context.Context, state *database.CloudSyncState) error {
	cloudSyncStateMu.Lock()
	defer cloudSyncStateMu.Unlock()

	return saveCloudSyncStateLocked(ctx, state)
}

// saveCloudSyncStateLocked requires cloudSyncStateMu.
func saveCloudSyncStateLocked(ctx context.Context, state *database.CloudSyncState) error {
	if state == nil {
		return fmt.Errorf("cloud sync state is nil")
	}

	db := database.GetDB()
	if db == nil {
		return fmt.Errorf("database not initialized")
	}

	if state.ID == 0 {
		state.ID = cloudSyncStateID
	}

	return db.Save(state).Error
}

// ResetCloudSyncState clears account-scoped sync progress so the next login starts from a clean bootstrap state.
func ResetCloudSyncState(ctx context.Context) error {
	return resetSyncProgress(ctx, true)
}

// A replacement key starts a new revision sequence, but pending local edits still belong to this account.
func resetSyncProgress(ctx context.Context, discardPending bool) error {
	return WithLocalSyncMutation(func() error {
		cloudSyncStateMu.Lock()
		defer cloudSyncStateMu.Unlock()
		db := database.GetDB()
		if db == nil {
			return fmt.Errorf("database not initialized")
		}
		return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			models := []any{&database.CloudSyncRecordVersion{}, &database.CloudSyncRetry{}}
			if discardPending {
				models = append(models, &database.CloudSyncHistory{})
			}
			for _, model := range models {
				if err := tx.Where("1 = 1").Delete(model).Error; err != nil {
					return err
				}
			}
			// Synced rows also contribute to the LWW baseline of the previous key.
			rows := tx.Model(&database.Oplog{}).Where("cloud_sync_discarded = ?", false)
			if !discardPending {
				rows = rows.Where("synced_to_cloud = ?", true)
			}
			if err := rows.Updates(map[string]any{"cloud_sync_discarded": true, "value": ""}).Error; err != nil {
				return err
			}
			if err := tx.Save(&database.CloudSyncState{ID: cloudSyncStateID}).Error; err != nil {
				return err
			}
			return ClearPendingRestoreSnapshot()
		})
	})
}

func UpdateCloudSyncState(ctx context.Context, update func(state *database.CloudSyncState)) (*database.CloudSyncState, error) {
	cloudSyncStateMu.Lock()
	defer cloudSyncStateMu.Unlock()
	state, err := loadCloudSyncStateLocked(ctx)
	if err != nil {
		return nil, err
	}

	if update != nil {
		update(state)
	}

	if err := saveCloudSyncStateLocked(ctx, state); err != nil {
		return nil, err
	}

	return state, nil
}

// MarkCloudSyncBootstrapPending keeps the UI in a syncing state until background bootstrap work completes.
func MarkCloudSyncBootstrapPending(ctx context.Context) {
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.Bootstrapped = false
		state.LastError = ""
		state.BackoffUntil = 0
		state.RetryCount = 0
	})
}

// MarkCloudSyncBootstrapComplete marks bootstrap complete after background restore or initial push finishes.
func MarkCloudSyncBootstrapComplete(ctx context.Context) {
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.Bootstrapped = true
		state.LastError = ""
		state.BackoffUntil = 0
		state.RetryCount = 0
	})
}

// RecordCloudSyncBootstrapFailure persists background bootstrap errors for the settings UI.
func RecordCloudSyncBootstrapFailure(ctx context.Context, err error) {
	if err == nil {
		return
	}

	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.Bootstrapped = false
		state.LastError = err.Error()
		state.RetryCount++
		state.BackoffUntil = 0
	})
}

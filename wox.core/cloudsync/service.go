package cloudsync

import (
	"context"
	"fmt"
	"sync"
	"wox/database"
	"wox/util"
)

type Service struct {
	Manager        *CloudSyncManager
	Client         *CloudSyncHTTPClient
	DeviceClient   CloudSyncDeviceClient
	KeyManager     *KeyManager
	DeviceProvider CloudSyncDeviceProvider
	HistoryStore   CloudSyncHistoryStore
	BlobService    *BlobSyncService
}

type ServiceStatus struct {
	Enabled      bool                `json:"enabled"`
	DeviceID     string              `json:"device_id,omitempty"`
	KeyStatus    CloudSyncKeyStatus  `json:"key_status"`
	State        *CloudSyncStateView `json:"state,omitempty"`
	Progress     *CloudSyncProgress  `json:"progress,omitempty"`
	PendingCount int                 `json:"pending_count"`
}

type CloudSyncStateView struct {
	Cursor       string `json:"cursor"`
	LastPullTs   int64  `json:"last_pull_ts"`
	LastPushTs   int64  `json:"last_push_ts"`
	BackoffUntil int64  `json:"backoff_until"`
	RetryCount   int    `json:"retry_count"`
	LastError    string `json:"last_error"`
	Bootstrapped bool   `json:"bootstrapped"`
}

var (
	serviceMu sync.RWMutex
	service   *Service
)

func SetService(s *Service) {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	service = s
}

func GetService() *Service {
	serviceMu.RLock()
	defer serviceMu.RUnlock()
	return service
}

func (s *Service) StartManager(ctx context.Context) {
	if s == nil {
		return
	}
	if s.BlobService != nil {
		s.BlobService.StartWorker(ctx)
	}
	if s.Manager != nil {
		s.Manager.Start(ctx)
	}
}

// UpdateCurrentDevice refreshes server-side metadata for the local device without requiring a sync pass.
func (s *Service) UpdateCurrentDevice(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("cloud sync is not configured")
	}
	client := s.DeviceClient
	if client == nil {
		client = s.Client
	}
	if client == nil || s.DeviceProvider == nil {
		return fmt.Errorf("cloud sync is not configured")
	}

	deviceID, err := s.DeviceProvider.DeviceID(ctx)
	if err != nil {
		return fmt.Errorf("failed to get device id: %w", err)
	}
	_, err = client.UpdateDevice(ctx, CloudSyncDeviceUpdateRequest{
		DeviceID:   deviceID,
		DeviceName: resolveDeviceName(),
		Platform:   util.GetCurrentPlatform(),
	})
	if err != nil {
		return fmt.Errorf("cloud sync device update failed: %w", err)
	}
	return nil
}

// JoinCurrentDevice restores cloud sync eligibility for this local device only; callers decide whether background sync may run for the active plan.
func (s *Service) JoinCurrentDevice(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("cloud sync is not configured")
	}
	client := s.DeviceClient
	if client == nil {
		client = s.Client
	}
	if client == nil || s.DeviceProvider == nil {
		return fmt.Errorf("cloud sync is not configured")
	}

	deviceID, err := s.DeviceProvider.DeviceID(ctx)
	if err != nil {
		return fmt.Errorf("failed to get device id: %w", err)
	}
	_, err = client.JoinDevice(ctx, CloudSyncDeviceJoinRequest{
		DeviceID:   deviceID,
		DeviceName: resolveDeviceName(),
		Platform:   util.GetCurrentPlatform(),
	})
	if err != nil {
		return fmt.Errorf("cloud sync device join failed: %w", err)
	}
	_, _ = UpdateCloudSyncState(ctx, func(state *database.CloudSyncState) {
		state.LastError = ""
		state.BackoffUntil = 0
		state.RetryCount = 0
	})
	return nil
}

// ResetLocalState clears sync runtime and account-scoped local state during logout or account-server changes.
func (s *Service) ResetLocalState(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if s.Manager != nil {
		release, err := s.Manager.beginReset(ctx)
		if err != nil {
			return err
		}
		defer release()
	}
	if s.KeyManager != nil {
		if err := s.KeyManager.ClearLocalKey(ctx); err != nil {
			return err
		}
	}
	if s.BlobService != nil {
		s.BlobService.ResetAccountState()
	}
	return ResetCloudSyncState(ctx)
}

func (s *Service) Status(ctx context.Context) ServiceStatus {
	status := ServiceStatus{Enabled: s != nil}
	if s == nil {
		return status
	}

	if s.DeviceProvider != nil {
		if deviceID, err := s.DeviceProvider.DeviceID(ctx); err == nil {
			status.DeviceID = deviceID
		}
	}

	if s.KeyManager != nil {
		status.KeyStatus = s.KeyManager.GetStatus(ctx)
	}

	if s.Manager != nil {
		status.PendingCount = s.Manager.countPendingOplogs(ctx)
		progress := s.Manager.Progress()
		if progress.Active {
			status.Progress = &progress
		}
	}

	if state, err := LoadCloudSyncState(ctx); err == nil && state != nil {
		status.State = &CloudSyncStateView{
			Cursor:       state.Cursor,
			LastPullTs:   state.LastPullTs,
			LastPushTs:   state.LastPushTs,
			BackoffUntil: state.BackoffUntil,
			RetryCount:   state.RetryCount,
			LastError:    state.LastError,
			Bootstrapped: state.Bootstrapped,
		}
	}

	return status
}

func (s *Service) ListPluginBackups(ctx context.Context) ([]CloudSyncPluginBackupSummary, error) {
	if s == nil || s.Manager == nil {
		return nil, fmt.Errorf("cloud sync is not configured")
	}
	return s.Manager.ListPluginBackups(ctx)
}

func (s *Service) RestorePluginBackup(ctx context.Context, pluginID string) (CloudSyncPluginBackupRestoreResult, error) {
	if s == nil || s.Manager == nil {
		return CloudSyncPluginBackupRestoreResult{}, fmt.Errorf("cloud sync is not configured")
	}
	return s.Manager.RestorePluginBackup(ctx, pluginID)
}

func (s *Service) DeletePluginBackup(ctx context.Context, pluginID string) error {
	if s == nil || s.Manager == nil {
		return fmt.Errorf("cloud sync is not configured")
	}
	return s.Manager.DeletePluginBackup(ctx, pluginID)
}

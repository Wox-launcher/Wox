package ui

import (
	"context"
	"errors"
	"fmt"

	"wox/network"
	"wox/ui/contract"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/ocr"
)

// ManagedModelStatuses returns live download state for one model family.
func (s *CoreServices) ManagedModelStatuses(ctx context.Context, sessionID string, kind contract.ManagedModelKind) ([]contract.ManagedModelStatus, error) {
	ctx = uiServiceContext(ctx, sessionID)
	switch kind {
	case contract.ManagedModelOCR:
		status, err := ocr.GetPaddleModelStatus()
		if err != nil {
			return nil, err
		}
		return []contract.ManagedModelStatus{{
			ID: status.ID, DisplayName: status.DisplayName, Description: status.Description, Languages: status.Languages,
			Recommended: status.Recommended, Status: string(status.Status), DownloadProgress: status.DownloadProgress, SizeMB: status.SizeMB, Error: status.Error,
		}}, nil
	default:
		return nil, fmt.Errorf("unsupported managed model kind %q", kind)
	}
}

// ManagedModelEngineStatus returns live inference engine state for one model family.
func (s *CoreServices) ManagedModelEngineStatus(ctx context.Context, sessionID string, kind contract.ManagedModelKind) (contract.ManagedModelEngineStatus, error) {
	ctx = uiServiceContext(ctx, sessionID)
	switch kind {
	case contract.ManagedModelOCR:
		status, err := ocr.GetPaddleEngineStatus()
		if err != nil {
			return contract.ManagedModelEngineStatus{}, err
		}
		return contract.ManagedModelEngineStatus{State: status.State, Progress: status.Progress, Error: status.Error, Ready: status.Ready}, nil
	default:
		return contract.ManagedModelEngineStatus{}, fmt.Errorf("unsupported managed model kind %q", kind)
	}
}

// OperateManagedModel starts one asynchronous download or operates on a managed model.
func (s *CoreServices) OperateManagedModel(ctx context.Context, sessionID string, kind contract.ManagedModelKind, operation contract.ManagedModelOperation, modelID string) error {
	if network.IsOffline() && (operation == contract.ManagedModelOperationDownload || operation == contract.ManagedModelOperationDownloadEngine) {
		return network.ErrOffline
	}
	ctx = uiServiceContext(ctx, sessionID)
	switch kind {
	case contract.ManagedModelOCR:
		switch operation {
		case contract.ManagedModelOperationDownload:
			if modelID != ocr.ModelPaddlePPOCRv6Small {
				return errors.New("unsupported OCR model")
			}
			util.Go(ctx, "download OCR model", func() {
				if err := ocr.DownloadPaddleModel(ctx); err != nil {
					util.GetLogger().Error(ctx, "failed to download OCR model: "+diagnostic.ErrorKind(err))
				}
			})
			return nil
		case contract.ManagedModelOperationDownloadEngine:
			util.Go(ctx, "download OCR engine", func() {
				if err := ocr.DownloadPaddleEngine(ctx); err != nil {
					util.GetLogger().Error(ctx, "failed to download OCR engine: "+diagnostic.ErrorKind(err))
				}
			})
			return nil
		case contract.ManagedModelOperationDelete:
			return errors.New("OCR model deletion is not supported")
		default:
			return fmt.Errorf("unsupported managed model operation %q", operation)
		}
	default:
		return fmt.Errorf("unsupported managed model kind %q", kind)
	}
}

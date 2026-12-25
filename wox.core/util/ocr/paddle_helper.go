package ocr

import (
	"context"
	"errors"
	"fmt"
	"time"

	"wox/internal/rpc"
	"wox/internal/rpcprocess"
	"wox/internal/selfexec"
)

const (
	PaddleHelperTask           selfexec.Task = "paddle-ocr"
	paddleHelperIdleTimeout                  = 30 * time.Second
	paddleHelperRequestTimeout               = 60 * time.Second
)

type paddleHelperConfig struct {
	ModelDir, SherpaLibDir, ONNXLibDir string
}

type paddleHelperResponse struct {
	Result      Result
	Error       string
	Unavailable bool
}

// RunPaddleHelper keeps native inference and model weights in the worker process.
func RunPaddleHelper() int {
	var config paddleHelperConfig
	peer, err := rpcprocess.Connect(&config)
	if err != nil {
		return 1
	}
	defer peer.Close()
	return servePaddleHelper(peer, config)
}

// servePaddleHelper binds one immutable model installation for the life of the worker.
func servePaddleHelper(peer *rpc.Peer, config paddleHelperConfig) int {
	libs, initErr := NewNativeLibManager(config.SherpaLibDir, config.ONNXLibDir)
	manager := &PaddleModelManager{modelDir: config.ModelDir, runtimeManager: libs}
	rpc.Bind(peer, "recognize", func(ctx context.Context, path string) (any, error) {
		if initErr != nil {
			return paddleHelperResponse{Error: initErr.Error(), Unavailable: true}, nil
		}
		result, err := manager.recognizeDirect(ctx, path)
		resp := paddleHelperResponse{Result: result}
		if err != nil {
			resp.Error = err.Error()
			resp.Unavailable = errors.Is(err, ErrUnavailable)
		}
		return resp, nil
	})
	_ = peer.Serve()
	// Inference can still be returning from native code when the caller cancels.
	manager.runMu.Lock()
	defer manager.runMu.Unlock()
	manager.closeDirect(context.Background())
	return 0
}

// stopHelperLocked runs under runMu, including when a consumer is disabled during inference.
func (m *PaddleModelManager) stopHelperLocked() {
	if m.helperTimer != nil {
		m.helperTimer.Stop()
		m.helperTimer = nil
	}
	if m.helper != nil {
		_ = m.helper.Close()
		m.helper = nil
	}
}

// A stopped timer may already be waiting on runMu. Only the most recent deadline can retire the worker.
func (m *PaddleModelManager) scheduleHelperCloseLocked(delay time.Duration) {
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		m.runMu.Lock()
		defer m.runMu.Unlock()
		if m.helperTimer == timer {
			m.stopHelperLocked()
		}
	})
	m.helperTimer = timer
}

// recognizeViaHelper serializes model access and retires a cancelled or broken worker before reuse.
func (m *PaddleModelManager) recognizeViaHelper(ctx context.Context, imagePath string) (Result, error) {
	if err := verifyPaddleModelFiles(m.modelDir); err != nil {
		return Result{}, fmt.Errorf("PaddleOCR model is not ready: %w", err)
	}
	if err := m.runtimeManager.EnsureNativeLibraries(ctx); err != nil {
		return Result{}, fmt.Errorf("prepare ONNX Runtime: %w", err)
	}

	m.runMu.Lock()
	defer m.runMu.Unlock()
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if m.helperTimer != nil {
		m.helperTimer.Stop()
		m.helperTimer = nil
	}
	if m.helper != nil {
		select {
		case <-m.helper.Peer.Done():
			m.stopHelperLocked()
		default:
		}
	}
	if m.helper == nil {
		// A single request's deadline must not cancel the next user's session.
		child, err := rpcprocess.Start(context.Background(), rpcprocess.Spec{
			Task: PaddleHelperTask,
			Init: paddleHelperConfig{ModelDir: m.modelDir, SherpaLibDir: m.runtimeManager.sherpaLibDir, ONNXLibDir: m.runtimeManager.onnxRuntimeLibDir},
		})
		if err != nil {
			return Result{}, fmt.Errorf("%w: start PaddleOCR helper: %v", ErrUnavailable, err)
		}
		m.helper = child
	}

	reqCtx, cancel := context.WithTimeout(ctx, paddleHelperRequestTimeout)
	defer cancel()
	var resp paddleHelperResponse
	if err := m.helper.Peer.Call(reqCtx, "recognize", imagePath, &resp); err != nil {
		m.stopHelperLocked()
		if reqCtx.Err() != nil {
			return Result{}, reqCtx.Err()
		}
		return Result{}, fmt.Errorf("%w: PaddleOCR helper: %v", ErrUnavailable, err)
	}
	if len(m.workflowConsumers) == 0 {
		m.stopHelperLocked()
	} else {
		m.scheduleHelperCloseLocked(paddleHelperIdleTimeout)
	}
	if resp.Error != "" {
		if resp.Unavailable {
			return Result{}, fmt.Errorf("%w: %s", ErrUnavailable, resp.Error)
		}
		return Result{}, errors.New(resp.Error)
	}
	return resp.Result, nil
}

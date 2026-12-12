package ocr

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
	"wox/internal/selfexec"
)

const (
	PaddleHelperTask           selfexec.Task = "paddle-ocr"
	paddleHelperIdleTimeout                  = 30 * time.Second
	paddleHelperRequestTimeout               = 60 * time.Second
)

type paddleHelperRequest struct {
	ModelDir     string `json:"modelDir"`
	SherpaLibDir string `json:"sherpaLibDir"`
	ONNXLibDir   string `json:"onnxLibDir"`
	ImagePath    string `json:"imagePath"`
}

type paddleHelperResponse struct {
	Result      Result `json:"result"`
	Error       string `json:"error,omitempty"`
	Unavailable bool   `json:"unavailable,omitempty"`
}

type paddleHelperProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	waitCh chan error
}

// close ends the worker stdin stream and reaps the child process without blocking indefinitely.
func (h *paddleHelperProcess) close() {
	if h == nil {
		return
	}
	if h.stdin != nil {
		_ = h.stdin.Close()
	}
	select {
	case <-h.waitCh:
	case <-time.After(2 * time.Second):
		if h.cmd != nil && h.cmd.Process != nil {
			_ = h.cmd.Process.Kill()
		}
		<-h.waitCh
	}
}

// RunPaddleHelper serves PaddleOCR requests sequentially in an isolated process so ONNX Runtime
// and model weights stay out of the main launcher's resident memory.
func RunPaddleHelper(in io.Reader, out io.Writer) int {
	decoder := json.NewDecoder(in)
	encoder := json.NewEncoder(out)

	var (
		manager      *PaddleModelManager
		modelDir     string
		sherpaLibDir string
		onnxLibDir   string
	)
	defer func() {
		if manager != nil {
			manager.closeDirect(context.Background())
		}
	}()

	for {
		var req paddleHelperRequest
		if err := decoder.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return 0
			}
			return 1
		}

		if manager == nil || modelDir != req.ModelDir || sherpaLibDir != req.SherpaLibDir || onnxLibDir != req.ONNXLibDir {
			if manager != nil {
				manager.closeDirect(context.Background())
				manager = nil
			}
			runtimeManager, err := NewNativeLibManager(req.SherpaLibDir, req.ONNXLibDir)
			if err != nil {
				if encodeErr := encoder.Encode(paddleHelperResponse{Error: err.Error(), Unavailable: true}); encodeErr != nil {
					return 1
				}
				continue
			}
			manager = &PaddleModelManager{
				modelDir:       req.ModelDir,
				runtimeManager: runtimeManager,
				status:         newPaddleModelStatus(ModelDownloadStateNotDownloaded, 0, ""),
			}
			modelDir, sherpaLibDir, onnxLibDir = req.ModelDir, req.SherpaLibDir, req.ONNXLibDir
		}

		result, err := manager.recognizeDirect(context.Background(), req.ImagePath)
		resp := paddleHelperResponse{Result: result}
		if err != nil {
			resp.Error = err.Error()
			resp.Unavailable = errors.Is(err, ErrUnavailable)
		}
		if encodeErr := encoder.Encode(resp); encodeErr != nil {
			return 1
		}
	}
}

func (m *PaddleModelManager) stopHelperLocked() *paddleHelperProcess {
	if m.helperTimer != nil {
		m.helperTimer.Stop()
		m.helperTimer = nil
	}
	h := m.helper
	m.helper = nil
	m.helperGeneration++
	return h
}

func (m *PaddleModelManager) startHelper() (*paddleHelperProcess, uint64, error) {
	cmd, err := selfexec.Command(context.Background(), PaddleHelperTask)
	if err != nil {
		return nil, 0, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, 0, err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, 0, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, 0, err
	}
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()
	h := &paddleHelperProcess{
		cmd:    cmd,
		stdin:  stdin,
		stdout: bufio.NewReader(stdoutPipe),
		waitCh: waitCh,
	}
	m.engineMu.Lock()
	m.helper = h
	m.helperGeneration++
	gen := m.helperGeneration
	m.engineMu.Unlock()
	return h, gen, nil
}

func (m *PaddleModelManager) hasWorkflowConsumers() bool {
	m.consumerMu.Lock()
	defer m.consumerMu.Unlock()
	return len(m.workflowConsumers) > 0
}

func (m *PaddleModelManager) recognizeViaHelper(ctx context.Context, imagePath string) (Result, error) {
	if err := verifyPaddleModelFiles(m.modelDir); err != nil {
		return Result{}, fmt.Errorf("PaddleOCR model is not ready: %w", err)
	}
	if err := m.runtimeManager.EnsureNativeLibraries(ctx); err != nil {
		return Result{}, fmt.Errorf("prepare ONNX Runtime: %w", err)
	}

	m.runMu.Lock()
	defer m.runMu.Unlock()

	m.engineMu.Lock()
	if m.helperTimer != nil {
		m.helperTimer.Stop()
		m.helperTimer = nil
	}
	m.helperInUse = true
	h := m.helper
	gen := m.helperGeneration
	m.engineMu.Unlock()

	defer func() {
		m.engineMu.Lock()
		m.helperInUse = false
		m.engineMu.Unlock()
	}()

	if h == nil {
		var err error
		h, gen, err = m.startHelper()
		if err != nil {
			return Result{}, fmt.Errorf("%w: start PaddleOCR helper: %v", ErrUnavailable, err)
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, paddleHelperRequestTimeout)
	defer cancel()

	req := paddleHelperRequest{
		ModelDir:     m.modelDir,
		SherpaLibDir: m.runtimeManager.sherpaLibDir,
		ONNXLibDir:   m.runtimeManager.onnxRuntimeLibDir,
		ImagePath:    imagePath,
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return Result{}, fmt.Errorf("marshal PaddleOCR request: %w", err)
	}
	payload = append(payload, '\n')
	if _, err := h.stdin.Write(payload); err != nil {
		m.engineMu.Lock()
		stale := m.stopHelperLocked()
		m.engineMu.Unlock()
		stale.close()
		return Result{}, fmt.Errorf("%w: write PaddleOCR request: %v", ErrUnavailable, err)
	}

	type readOutcome struct {
		line []byte
		err  error
	}
	readCh := make(chan readOutcome, 1)
	var readOnce sync.Once
	go func() {
		line, readErr := h.stdout.ReadBytes('\n')
		readOnce.Do(func() {
			readCh <- readOutcome{line: line, err: readErr}
		})
	}()

	var outcome readOutcome
	select {
	case <-reqCtx.Done():
		m.engineMu.Lock()
		stale := m.stopHelperLocked()
		m.engineMu.Unlock()
		stale.close()
		return Result{}, reqCtx.Err()
	case outcome = <-readCh:
	}

	if outcome.err != nil {
		m.engineMu.Lock()
		stale := m.stopHelperLocked()
		m.engineMu.Unlock()
		stale.close()
		return Result{}, fmt.Errorf("%w: read PaddleOCR response: %v", ErrUnavailable, outcome.err)
	}

	var resp paddleHelperResponse
	if err := json.Unmarshal(outcome.line, &resp); err != nil {
		m.engineMu.Lock()
		stale := m.stopHelperLocked()
		m.engineMu.Unlock()
		stale.close()
		return Result{}, fmt.Errorf("%w: decode PaddleOCR response: %v", ErrUnavailable, err)
	}

	if m.hasWorkflowConsumers() {
		m.engineMu.Lock()
		if m.helper == h && m.helperGeneration == gen {
			m.helperTimer = time.AfterFunc(paddleHelperIdleTimeout, func() {
				m.engineMu.Lock()
				if m.helper != h || m.helperGeneration != gen || m.helperInUse {
					m.engineMu.Unlock()
					return
				}
				stale := m.stopHelperLocked()
				m.engineMu.Unlock()
				stale.close()
			})
		}
		m.engineMu.Unlock()
	} else {
		m.engineMu.Lock()
		stale := m.stopHelperLocked()
		m.engineMu.Unlock()
		stale.close()
	}

	if resp.Error != "" {
		if resp.Unavailable {
			return Result{}, fmt.Errorf("%w: %s", ErrUnavailable, resp.Error)
		}
		return Result{}, errors.New(resp.Error)
	}
	return resp.Result, nil
}

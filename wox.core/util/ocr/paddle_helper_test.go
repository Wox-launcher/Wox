package ocr

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunPaddleHelperSequentialRequestsAndEOF(t *testing.T) {
	tmpDir := t.TempDir()
	var stdin bytes.Buffer
	encoder := json.NewEncoder(&stdin)

	for i := range 2 {
		req := paddleHelperRequest{
			ModelDir:     filepath.Join(tmpDir, "missing-model"),
			SherpaLibDir: filepath.Join(tmpDir, "sherpa"),
			ONNXLibDir:   filepath.Join(tmpDir, "onnx"),
			ImagePath:    filepath.Join(tmpDir, "image.png"),
		}
		if i == 1 {
			req.ModelDir = filepath.Join(tmpDir, "missing-model-2")
		}
		if err := encoder.Encode(req); err != nil {
			t.Fatalf("encode request %d: %v", i, err)
		}
	}

	var stdout bytes.Buffer
	if code := RunPaddleHelper(&stdin, &stdout); code != 0 {
		t.Fatalf("RunPaddleHelper exit code = %d, want 0", code)
	}

	decoder := json.NewDecoder(&stdout)
	for i := range 2 {
		var resp paddleHelperResponse
		if err := decoder.Decode(&resp); err != nil {
			t.Fatalf("decode response %d: %v", i, err)
		}
		if resp.Error == "" || !strings.Contains(resp.Error, "PaddleOCR model is not ready") {
			t.Fatalf("response %d error = %q, want model-not-ready", i, resp.Error)
		}
	}
}

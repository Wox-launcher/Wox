package ocr

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/internal/rpc"
)

// A recognition error must leave the same connection usable without requiring native models.
func TestRunPaddleHelperSequentialRequestsAndEOF(t *testing.T) {
	root := t.TempDir()
	config := paddleHelperConfig{
		ModelDir:     filepath.Join(root, "missing-model"),
		SherpaLibDir: filepath.Join(root, "sherpa"),
		ONNXLibDir:   filepath.Join(root, "onnx"),
	}
	left, right := net.Pipe()
	parent, child := rpc.New(left), rpc.New(right)
	defer parent.Close()
	defer child.Close()
	go parent.Serve()
	done := make(chan int, 1)
	go func() { done <- servePaddleHelper(child, config) }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for i := range 2 {
		var resp paddleHelperResponse
		if err := parent.Call(ctx, "recognize", filepath.Join(root, "image.png"), &resp); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(resp.Error, "PaddleOCR model is not ready") {
			t.Fatalf("response %d error = %q", i, resp.Error)
		}
	}
	parent.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit status %d", code)
		}
	case <-ctx.Done():
		t.Fatal("worker did not exit on disconnect")
	}
}

//go:build darwin

package ocr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMacOSVisionOCRHelperProcess(t *testing.T) {
	if IsMacOSVisionOCRHelperProcess() {
		os.Exit(RunMacOSVisionOCRHelper(os.Stdin, os.Stdout))
	}
}

func TestRunMacOSVisionOCRHelperRoundTrip(t *testing.T) {
	var out bytes.Buffer
	if code := RunMacOSVisionOCRHelper(bytes.NewBufferString("{invalid"), &out); code != 1 {
		t.Fatalf("expected exit code 1 for invalid JSON, got %d", code)
	}

	out.Reset()
	payload, err := json.Marshal(Request{ImagePath: filepath.Join(t.TempDir(), "missing.png")})
	if err != nil {
		t.Fatal(err)
	}
	if code := RunMacOSVisionOCRHelper(bytes.NewReader(payload), &out); code != 0 {
		t.Fatalf("expected exit code 0 for valid JSON request, got %d", code)
	}

	var resp macOSVisionOCRHelperResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("decode helper response: %v", err)
	}
	if !resp.Unavailable || resp.Error == "" {
		t.Fatalf("expected unavailable error response, got %+v", resp)
	}
}

func TestMacOSVisionOCRHelperSubprocess(t *testing.T) {
	previousCommand := macOSVisionOCRHelperCommand
	macOSVisionOCRHelperCommand = func(ctx context.Context, executable string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestMacOSVisionOCRHelperProcess$")
		cmd.Env = append(os.Environ(), macOSVisionOCRHelperEnv+"=1")
		return cmd
	}
	defer func() {
		macOSVisionOCRHelperCommand = previousCommand
	}()

	imagePath := filepath.Join(t.TempDir(), "blank.png")
	img := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	file, err := os.Create(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	result, err := Recognize(context.Background(), Request{ImagePath: imagePath})
	if err != nil {
		t.Fatalf("Recognize via helper failed: %v", err)
	}
	if result.Engine != EngineMacOSVision {
		t.Fatalf("expected engine %q, got %q", EngineMacOSVision, result.Engine)
	}

	_, err = recognizePlatform(context.Background(), Request{ImagePath: filepath.Join(t.TempDir(), "missing.png")})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable from helper, got %v", err)
	}
}

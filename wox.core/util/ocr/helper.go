package ocr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
)

const macOSVisionOCRHelperEnv = "WOX_MACOS_VISION_OCR_HELPER"

type macOSVisionOCRHelperResponse struct {
	Result      Result `json:"result"`
	Error       string `json:"error,omitempty"`
	Unavailable bool   `json:"unavailable,omitempty"`
}

// IsMacOSVisionOCRHelperProcess identifies the short-lived Vision OCR helper
// spawned before normal Wox startup so Vision and CoreML stay out of the main process.
func IsMacOSVisionOCRHelperProcess() bool {
	return runtime.GOOS == "darwin" && os.Getenv(macOSVisionOCRHelperEnv) == "1"
}

// RunMacOSVisionOCRHelper reads one JSON Request from stdin, runs platform OCR,
// and writes the JSON response to stdout.
func RunMacOSVisionOCRHelper(stdin io.Reader, stdout io.Writer) int {
	var request Request
	if err := json.NewDecoder(stdin).Decode(&request); err != nil {
		return 1
	}

	result, err := recognizeMacOSVisionDirect(context.Background(), request)
	response := macOSVisionOCRHelperResponse{Result: result}
	if err != nil {
		response.Error = err.Error()
		response.Unavailable = errors.Is(err, ErrUnavailable)
	}
	if encodeErr := json.NewEncoder(stdout).Encode(response); encodeErr != nil {
		return 1
	}
	return 0
}

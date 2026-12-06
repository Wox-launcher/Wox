package ocr

import (
	"context"
	"errors"
	"io"
	"wox/internal/selfexec"
)

const VisionHelperTask selfexec.Task = "vision-ocr"

type macOSVisionOCRHelperResponse struct {
	Result      Result `json:"result"`
	Error       string `json:"error,omitempty"`
	Unavailable bool   `json:"unavailable,omitempty"`
}

// RunMacOSVisionOCRHelper keeps engine failures in the OCR response so callers can distinguish unavailability.
func RunMacOSVisionOCRHelper(stdin io.Reader, stdout io.Writer) int {
	return selfexec.ServeJSON(stdin, stdout, func(request Request) macOSVisionOCRHelperResponse {
		result, err := recognizeMacOSVisionDirect(context.Background(), request)
		response := macOSVisionOCRHelperResponse{Result: result}
		if err != nil {
			response.Error = err.Error()
			response.Unavailable = errors.Is(err, ErrUnavailable)
		}
		return response
	})
}

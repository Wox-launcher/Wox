//go:build windows

package ocr

import (
	"context"
	"errors"
	"io"
	"wox/internal/selfexec"
)

const WindowsMediaHelperTask selfexec.Task = "windows-ocr"

type windowsMediaOCRHelperResponse struct {
	Result      Result `json:"result"`
	Error       string `json:"error,omitempty"`
	Unavailable bool   `json:"unavailable,omitempty"`
}

// RunWindowsMediaOCRHelper isolates WinRT Media.Ocr and WIC allocations in a short-lived process.
func RunWindowsMediaOCRHelper(stdin io.Reader, stdout io.Writer) int {
	return selfexec.ServeJSON(stdin, stdout, func(request Request) windowsMediaOCRHelperResponse {
		result, err := recognizeWindowsWithMediaOCRDirect(context.Background(), request)
		response := windowsMediaOCRHelperResponse{Result: result}
		if err != nil {
			response.Error = err.Error()
			response.Unavailable = errors.Is(err, ErrUnavailable)
		}
		return response
	})
}

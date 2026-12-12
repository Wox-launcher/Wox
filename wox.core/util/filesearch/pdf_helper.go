package filesearch

import (
	"context"
	"errors"
	"io"
	"time"
	"wox/internal/selfexec"
	"wox/util"
)

const (
	PDFExtractHelperTask    selfexec.Task = "pdf-extract"
	pdfExtractHelperTimeout               = 30 * time.Second
)

type pdfExtractRequest struct {
	Path     string `json:"path"`
	MaxBytes int64  `json:"maxBytes"`
}

type pdfExtractResponse struct {
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// RunPDFExtractHelper isolates pure-Go PDF parsing and its temporary allocations in a short-lived process.
func RunPDFExtractHelper(in io.Reader, out io.Writer) int {
	util.InitChildLogger(io.Discard, "info")
	return selfexec.ServeJSON(in, out, func(req pdfExtractRequest) pdfExtractResponse {
		text, err := extractPDFTextDirect(req.Path, req.MaxBytes)
		resp := pdfExtractResponse{Text: text}
		if err != nil {
			resp.Error = err.Error()
		}
		return resp
	})
}

func extractPDFTextViaHelper(ctx context.Context, path string, maxBytes int64) (string, error) {
	if maxBytes <= 0 {
		return "", nil
	}
	helperCtx, cancel := context.WithTimeout(ctx, pdfExtractHelperTimeout)
	defer cancel()

	var resp pdfExtractResponse
	if err := selfexec.CallJSON(helperCtx, PDFExtractHelperTask, pdfExtractRequest{Path: path, MaxBytes: maxBytes}, &resp); err != nil {
		return "", err
	}
	if resp.Error != "" {
		return "", errors.New(resp.Error)
	}
	return resp.Text, nil
}

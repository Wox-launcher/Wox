package plugin

import (
	"context"
	"fmt"
	"strings"
	"wox/util/clipboard"
	"wox/util/diagnostic"
)

// CopyIfUnchangedStatus describes the outcome of a conditional clipboard write.
type CopyIfUnchangedStatus string

const (
	CopyIfUnchangedStatusWritten            CopyIfUnchangedStatus = "written"
	CopyIfUnchangedStatusSkippedChanged     CopyIfUnchangedStatus = "skipped_changed"
	CopyIfUnchangedStatusSkippedUnsupported CopyIfUnchangedStatus = "skipped_unsupported"
	CopyIfUnchangedStatusFailed             CopyIfUnchangedStatus = "failed"
)

// GetClipboardRevisionOption is reserved for future clipboard revision options.
type GetClipboardRevisionOption struct{}

// GetClipboardRevisionResult returns an opaque monotonic clipboard revision token.
type GetClipboardRevisionResult struct {
	Success   bool   `json:"Success"`
	Supported bool   `json:"Supported"`
	Revision  string `json:"Revision,omitempty"`
	ErrMsg    string `json:"ErrMsg,omitempty"`
}

// CopyIfUnchangedOption requests writing Content only if the clipboard still matches ExpectedRevision.
type CopyIfUnchangedOption struct {
	ExpectedRevision string     `json:"ExpectedRevision"`
	Content          CopyParams `json:"Content"`
}

// CopyIfUnchangedResult reports whether the conditional clipboard write landed or was skipped.
type CopyIfUnchangedResult struct {
	Success     bool                  `json:"Success"`
	Written     bool                  `json:"Written"`
	Status      CopyIfUnchangedStatus `json:"Status"`
	NewRevision string                `json:"NewRevision,omitempty"`
	ErrMsg      string                `json:"ErrMsg,omitempty"`
}

// CopyTextForHost lets in-process adapters confirm clipboard publication without changing the SDK's Copy signature.
func (a *APIImpl) CopyTextForHost(ctx context.Context, text string, concealed, transient bool) error {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityClipboardWrite) {
		return fmt.Errorf("permission denied: clipboard_write capability not declared")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return clipboard.WriteMarkedText(text, concealed, transient)
}

// GetClipboardRevision returns an opaque revision token representing the current clipboard generation.
func (a *APIImpl) GetClipboardRevision(_ context.Context, _ GetClipboardRevisionOption) GetClipboardRevisionResult {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityClipboardWrite) {
		return GetClipboardRevisionResult{ErrMsg: "permission denied: clipboard_write capability not declared"}
	}
	rev, supported := clipboard.Revision()
	return GetClipboardRevisionResult{
		Success:   true,
		Supported: supported,
		Revision:  rev,
	}
}

// CopyIfUnchanged writes Content to the system clipboard only if the clipboard revision still matches ExpectedRevision.
func (a *APIImpl) CopyIfUnchanged(ctx context.Context, option CopyIfUnchangedOption) CopyIfUnchangedResult {
	if a.pluginInstance == nil || !a.pluginInstance.HasCapability(PluginCapabilityClipboardWrite) {
		return CopyIfUnchangedResult{
			Status: CopyIfUnchangedStatusFailed,
			ErrMsg: "permission denied: clipboard_write capability not declared",
		}
	}
	expected := strings.TrimSpace(option.ExpectedRevision)
	if expected == "" {
		return CopyIfUnchangedResult{
			Status: CopyIfUnchangedStatusFailed,
			ErrMsg: "ExpectedRevision is required",
		}
	}
	if option.Content.Type != CopyTypePlainText && option.Content.Type != CopyTypeImage {
		return CopyIfUnchangedResult{
			Status: CopyIfUnchangedStatusFailed,
			ErrMsg: "unsupported copy type",
		}
	}

	written, supported, newRev, err := clipboard.WriteIfUnchanged(expected, func(writer *clipboard.ConditionalWriter) error {
		return writeClipboardContentWithWriter(ctx, option.Content, writer)
	})
	if err != nil {
		a.Log(ctx, LogLevelError, fmt.Sprintf("failed to write clipboard conditionally: %s", diagnostic.ErrorKind(err)))
		return CopyIfUnchangedResult{
			Status:      CopyIfUnchangedStatusFailed,
			NewRevision: newRev,
			ErrMsg:      err.Error(),
		}
	}
	if !supported {
		return CopyIfUnchangedResult{
			Success: true,
			Written: false,
			Status:  CopyIfUnchangedStatusSkippedUnsupported,
		}
	}
	if !written {
		return CopyIfUnchangedResult{
			Success:     true,
			Written:     false,
			Status:      CopyIfUnchangedStatusSkippedChanged,
			NewRevision: newRev,
		}
	}
	return CopyIfUnchangedResult{
		Success:     true,
		Written:     true,
		Status:      CopyIfUnchangedStatusWritten,
		NewRevision: newRev,
	}
}

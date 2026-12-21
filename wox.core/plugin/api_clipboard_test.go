package plugin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClipboardConditionalWritePermissionsAndValidation(t *testing.T) {
	ctx := context.Background()

	noCap := NewAPI(sandboxedInstance("cb-no-cap", nil))
	revDenied := noCap.GetClipboardRevision(ctx, GetClipboardRevisionOption{})
	assert.False(t, revDenied.Success)
	assert.Contains(t, revDenied.ErrMsg, "permission denied")

	copyDenied := noCap.CopyIfUnchanged(ctx, CopyIfUnchangedOption{
		ExpectedRevision: "wox-cb:1",
		Content:          CopyParams{Type: CopyTypePlainText, Text: "hi"},
	})
	assert.False(t, copyDenied.Success)
	assert.Equal(t, CopyIfUnchangedStatusFailed, copyDenied.Status)
	assert.Contains(t, copyDenied.ErrMsg, "permission denied")

	withCap := NewAPI(sandboxedInstance("cb-with-cap", nil, PluginCapabilityClipboardWrite))
	missingRev := withCap.CopyIfUnchanged(ctx, CopyIfUnchangedOption{
		Content: CopyParams{Type: CopyTypePlainText, Text: "hi"},
	})
	assert.False(t, missingRev.Success)
	assert.Equal(t, CopyIfUnchangedStatusFailed, missingRev.Status)
	assert.Contains(t, missingRev.ErrMsg, "ExpectedRevision")

	badType := withCap.CopyIfUnchanged(ctx, CopyIfUnchangedOption{
		ExpectedRevision: "wox-cb:1",
		Content:          CopyParams{Type: CopyType("unknown")},
	})
	assert.False(t, badType.Success)
	assert.Equal(t, CopyIfUnchangedStatusFailed, badType.Status)
}

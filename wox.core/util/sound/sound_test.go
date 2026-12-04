package sound

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPlayFileRejectsMissingOrDirectory(t *testing.T) {
	ctx := context.Background()
	assert.Error(t, PlayFile(ctx, filepath.Join(t.TempDir(), "missing.wav")))
	assert.Error(t, PlayFile(ctx, t.TempDir()))
}

package launcher

import "testing"

// An untrusted remote URL must never be handed to a local PDF renderer or media player.
func TestFileMediaRejectsRemoteResources(t *testing.T) {
	first := &filePreviewController{lifecycleCtx: t.Context()}
	second := &filePreviewController{lifecycleCtx: t.Context()}
	defer first.releaseMedia()
	defer second.releaseMedia()
	file := filePreviewContent{Path: "https://example.invalid/movie.mp4", MediaKind: fileVideo}
	first.activateMedia(file)
	second.activateMedia(file)
	active := first.media
	if active == nil || !active.failed || second.media == active {
		t.Fatal("media session isolation or path validation failed")
	}
	first.activateMedia(file)
	if first.media != active {
		t.Fatal("reconciliation replaced the active session")
	}
	first.releaseMedia()
	if active.ctx.Err() == nil || second.media.ctx.Err() != nil {
		t.Fatal("release must cancel only the current window")
	}
}

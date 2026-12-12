package launcher

import (
	"context"
	"image"
	"path/filepath"
	"testing"
	"time"

	"wox/util/audio"
)

type previewBackend struct {
	audio.Backend
	started chan audio.MediaStartOptions
	player  *previewPlayer
}
type previewPlayer struct {
	audio.MediaHandle
	actions  chan string
	position float64
}

func (b *previewBackend) StartMedia(_ context.Context, opts audio.MediaStartOptions, _ audio.BackendCallbacks) (audio.MediaHandle, error) {
	b.started <- opts
	return b.player, nil
}
func (p *previewPlayer) SetVolume(volume float64) error {
	if volume == 0 {
		p.actions <- "mute"
	} else {
		p.actions <- "unmute"
	}
	return nil
}
func (p *previewPlayer) Pause() error             { p.actions <- "pause"; return nil }
func (p *previewPlayer) Resume() error            { p.actions <- "play"; return nil }
func (p *previewPlayer) Stop() error              { p.actions <- "stop"; return nil }
func (p *previewPlayer) Seek(at float64) error    { p.position = at; p.actions <- "seek"; return nil }
func (p *previewPlayer) VideoFrame() *image.RGBA  { return image.NewRGBA(image.Rect(0, 0, 16, 8)) }
func (p *previewPlayer) DurationSeconds() float64 { return 60 }
func (p *previewPlayer) PositionSeconds() float64 { return p.position }

// Supply synchronous UI dispatch so the worker and test exercise the same
// ownership model as the live preview, including cancellation during a frame.
func TestFileMediaLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "movie.mp4")
	b := &previewBackend{started: make(chan audio.MediaStartOptions, 2), player: &previewPlayer{actions: make(chan string, 8)}}
	defer audio.SetBackendForTest(b)()
	app := bindTestApp(&App{
		visible: true, lifecycleCtx: t.Context(),
		querySession: queryController{query: plainQuery{QueryID: "preview"}},
		resultList: resultController{resultsQueryID: "preview", results: []queryResult{
			{ID: "movie", Preview: queryPreview{PreviewType: "file", PreviewData: path}},
			{ID: "other", Preview: queryPreview{PreviewType: "text", PreviewData: "other"}},
		}},
		filePreview: filePreviewController{filePreviews: map[string]filePreviewContent{path: {Path: path, Kind: "media", MediaKind: fileVideo}}},
	})
	c := &app.filePreview
	defer c.releaseMedia()
	pending := make(chan func())
	c.runOnUI = func(_ string, fn func()) error {
		done := make(chan struct{})
		select {
		case pending <- func() { fn(); close(done) }:
		case <-t.Context().Done():
			return context.Canceled
		}
		<-done
		return nil
	}
	wait := func(action string) {
		t.Helper()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			select {
			case fn := <-pending:
				fn()
				if action == "ready" && !c.media.loading {
					return
				}
			case got := <-b.player.actions:
				if got != action {
					t.Fatalf("got %s, want %s", got, action)
				}
				return
			case <-timer.C:
				t.Fatalf("timeout waiting for %s", action)
			}
		}
	}
	for _, hide := range []bool{false, true} {
		app.resultList.selected = 0
		app.previews.reconcileSelectedPreviewOnUI()
		wait("ready")
		opts := <-b.started
		if !opts.Video || !opts.StartPaused || opts.Source != path || app.webView.webViewPreviewData != "" {
			t.Fatalf("invalid preview %+v", opts)
		}
		s := c.media
		if s.frame == nil || s.duration != 60 {
			t.Fatal("missing preroll")
		}
		app.previews.reconcileSelectedPreviewOnUI()
		if c.media != s || len(b.started) != 0 {
			t.Fatal("same file restarted")
		}
		c.setMediaVolume(s, 0)
		wait("mute")
		c.setMediaVolume(s, 0.5)
		wait("unmute")
		c.seekPlayback(s, 10)
		wait("seek")
		c.togglePlayback(s)
		wait("play")
		c.togglePlayback(s)
		wait("pause")
		c.togglePlayback(s)
		wait("play")
		if hide {
			app.visible = false
		} else {
			app.resultList.selected = 1
		}
		app.previews.reconcileSelectedPreviewOnUI()
		wait("stop")
		if c.media != nil || s.ctx.Err() == nil {
			t.Fatal("old session retained")
		}
		c.publishMedia(s, func() bool { t.Fatal("accepted a stale frame"); return false })
		c.togglePlayback(s)
		if len(b.player.actions) != 0 {
			t.Fatal("old button restarted playback")
		}
	}
}

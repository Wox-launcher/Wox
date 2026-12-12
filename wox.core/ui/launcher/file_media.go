package launcher

import (
	"context"
	"path/filepath"
	"time"

	"wox/ui/launcher/internal/pdfpreview"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/audio"
)

type fileMediaKind string

const (
	filePDF   fileMediaKind = "pdf"
	fileAudio fileMediaKind = "audio"
	fileVideo fileMediaKind = "video"
)

// Only the selected preview owns native resources. A worker may still be
// unwinding when another file at the same path is selected, so callbacks must
// check session identity, not just the path.
type fileMediaSession struct {
	path                   string
	kind                   fileMediaKind
	ctx                    context.Context
	cancel                 context.CancelFunc
	frame                  *woxui.Image
	page, pages            int
	loading, failed, ended bool
	position, duration     float64
	desired                playbackRequest
	commands               chan playbackRequest
}

type playbackRequest struct {
	playing bool
	volume  float64
	seek    float64
	seekID  uint64
}

// activateMedia starts only after inspection and the large-file gate.
func (c *filePreviewController) activateMedia(file filePreviewContent) {
	if c.media != nil && c.media.path == file.Path && c.media.kind == file.MediaKind {
		return
	}
	c.releaseMedia()
	ctx, cancel := context.WithCancel(c.lifecycleCtx)
	s := &fileMediaSession{path: file.Path, kind: file.MediaKind, ctx: ctx, cancel: cancel, commands: make(chan playbackRequest, 1)}
	c.media = s
	c.mediaRevision++
	if !filepath.IsAbs(file.Path) {
		s.failed = true
		return
	}
	if s.kind == filePDF {
		c.loadPage(s, 1)
		return
	}
	s.loading = true
	if c.mediaVolume == 0 {
		c.mediaVolume = 1
	}
	if !c.mediaMuted {
		s.desired.volume = c.mediaVolume
	}
	initialVolume := s.desired.volume
	util.Go(ctx, "prepare local file playback", func() { c.playMedia(s, initialVolume) })
}

func (c *filePreviewController) releaseMedia() {
	if c.media != nil {
		c.media.cancel()
		c.media = nil
		c.mediaRevision++
	}
}

// publishMedia synchronously transfers a single frame to the UI. This also
// bounds the number of frames staged behind a busy window to one per worker.
func (c *filePreviewController) publishMedia(s *fileMediaSession, apply func() bool) {
	if s.ctx.Err() != nil {
		return
	}
	_ = c.runOnUI("update file preview", func() {
		if c.media == s && s.ctx.Err() == nil && !c.isDestroyed() && apply() {
			c.mediaRevision++
			c.invalidate()
		}
	})
}

// Keep the previous page visible while rendering. At most one render is in flight.
func (c *filePreviewController) loadPage(s *fileMediaSession, page int) {
	if c.media != s || s.loading || page < 1 || (s.pages > 0 && page > s.pages) {
		return
	}
	s.loading = true
	c.mediaRevision++
	c.invalidate()
	util.Go(s.ctx, "render PDF page", func() {
		pixels, pages, err := pdfpreview.Render(s.ctx, s.path, page)
		var frame *woxui.Image
		if err == nil {
			frame, err = woxui.NewImageFromPackedRGBA(pixels)
		}
		c.publishMedia(s, func() bool {
			s.loading = false
			s.failed = err != nil
			if err == nil {
				s.frame, s.page, s.pages = frame, page, pages
			}
			return true
		})
	})
}

// Replace unconsumed drag positions. The latest complete request preserves
// both the seek and play/pause intent even if they arrive in the same frame.
func (c *filePreviewController) submitPlayback(s *fileMediaSession) {
	select {
	case <-s.commands:
	default:
	}
	s.commands <- s.desired
	c.mediaRevision++
	c.invalidate()
}

func (c *filePreviewController) togglePlayback(s *fileMediaSession) {
	if c.media != s || s.failed || s.loading || s.kind == filePDF {
		return
	}
	if s.ended {
		c.releaseMedia()
		c.activateMedia(filePreviewContent{Path: s.path, MediaKind: s.kind})
		s = c.media
	}
	s.desired.playing = !s.desired.playing
	c.submitPlayback(s)
}

func (c *filePreviewController) seekPlayback(s *fileMediaSession, value float64) {
	if c.media != s || s.duration <= 0 || s.failed || s.loading {
		return
	}
	duration := s.duration
	if s.ended {
		c.releaseMedia()
		c.activateMedia(filePreviewContent{Path: s.path, MediaKind: s.kind})
		s = c.media
	}
	s.desired.seekID++
	s.desired.seek = min(max(0, value), max(0, duration-0.05))
	s.position = s.desired.seek
	c.submitPlayback(s)
}

// Keep level and mute state per launcher, independent of system volume and
// plugin playback. Unmuting restores the last nonzero setting across files.
func (c *filePreviewController) setMediaVolume(s *fileMediaSession, volume float64) {
	if c.media != s || s.failed || s.kind == filePDF {
		return
	}
	volume = min(max(0, volume), 1)
	c.mediaMuted = volume == 0
	if volume > 0 {
		c.mediaVolume = volume
	}
	s.desired.volume = volume
	c.submitPlayback(s)
}

// One worker serializes all native handle operations, including disposal.
// Stream callbacks never stop a backend from its own decoder thread.
func (c *filePreviewController) playMedia(s *fileMediaSession, initialVolume float64) {
	failed := func() { c.publishMedia(s, func() bool { s.failed = true; s.loading = false; return true }) }
	terminal := make(chan audio.State, 1)
	video := s.kind == fileVideo
	handle, err := audio.DefaultBackend().StartMedia(s.ctx, audio.MediaStartOptions{
		Source: s.path, Volume: initialVolume, StartPaused: true, Video: video,
	}, audio.BackendCallbacks{OnState: func(state audio.State, _ string) {
		if state == audio.StateError || state == audio.StateEnded {
			select {
			case terminal <- state:
			default:
			}
		}
	}})
	if err != nil {
		failed()
		return
	}
	defer handle.Stop()
	player, ok := handle.(audio.LocalPlayback)
	if !ok {
		failed()
		return
	}
	active := playbackRequest{volume: initialVolume}
	var pausedSeek bool
	var frame *woxui.Image
	var duration float64
	next := time.NewTimer(0)
	defer next.Stop()
	deadline := time.Now().Add(10 * time.Second)
	waitingFrame := video
	for {
		select {
		case <-s.ctx.Done():
			return
		case state := <-terminal:
			if state == audio.StateError {
				failed()
				return
			}
			c.publishMedia(s, func() bool {
				s.ended = true
				s.loading = false
				s.desired.playing = false
				s.position = s.duration
				return true
			})
			return
		case request := <-s.commands:
			if s.ctx.Err() != nil {
				return
			}
			if request.volume != active.volume {
				if player.SetVolume(request.volume) != nil {
					failed()
					return
				}
			}
			if request.playing {
				pausedSeek = false
			}
			if request.seekID != active.seekID {
				pausedSeek = !request.playing
				if player.Seek(request.seek) != nil {
					failed()
					return
				}
				waitingFrame = video
				deadline = time.Now().Add(10 * time.Second)
			}
			if request.playing != active.playing {
				if request.playing {
					err = player.Resume()
				} else {
					err = player.Pause()
				}
				if err != nil {
					failed()
					return
				}
			}
			active = request
			next.Reset(0)
		case <-next.C:
			if video {
				if raw := player.VideoFrame(); raw != nil {
					frame, err = woxui.NewImageFromPackedRGBA(raw)
					if err != nil {
						failed()
						return
					}
					waitingFrame = false
				}
			}
			if duration <= 0 {
				duration = player.DurationSeconds()
			}
			if (duration <= 0 || (video && frame == nil)) && time.Now().After(deadline) {
				failed()
				return
			}
			position := player.PositionSeconds()
			if pausedSeek {
				position = active.seek
			}
			c.publishMedia(s, func() bool {
				if active.seekID != s.desired.seekID {
					return false
				}
				loading := duration <= 0 || (video && frame == nil)
				if s.frame == frame && s.position == position && s.duration == duration && s.loading == loading {
					return false
				}
				s.frame, s.position, s.duration, s.loading = frame, position, duration, loading
				return true
			})
			// A paused preview consumes no timer once preroll/seek has settled.
			if active.playing || duration <= 0 || (waitingFrame && time.Now().Before(deadline)) {
				delay := 200 * time.Millisecond
				if video {
					delay = time.Second / 30
				}
				next.Reset(delay)
			}
		}
	}
}

// Modified arrows preserve ordinary cursor movement and result navigation.
func (c *filePreviewController) onMediaKey(event woxui.KeyEvent) bool {
	s := c.media
	if s == nil || s.failed {
		return false
	}
	delta := 0
	switch {
	case hotkeyMatches(primaryHotkey("alt+left"), event):
		delta = -1
	case hotkeyMatches(primaryHotkey("alt+right"), event):
		delta = 1
	case s.kind != filePDF && hotkeyMatches(primaryHotkey("l"), event):
		if !event.Repeat {
			c.togglePlayback(s)
		}
		return true
	default:
		return false
	}
	if s.kind == filePDF {
		c.loadPage(s, s.page+delta)
	} else {
		c.seekPlayback(s, s.position+float64(delta*5))
	}
	return true
}

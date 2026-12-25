package mediaplayer

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"wox/common"
	"wox/common/widget"
)

const nowPlayingWidget = "now-playing"

// The homepage and desktop share one encoded thumbnail, never the source image.
type widgetCover struct {
	fingerprint [sha256.Size]byte
	image       string
}

// Cover art can arrive after the track starts or change without a title change.
// Key by its bytes so progress updates skip decoding, resizing and PNG encoding.
func (m *MediaPlayerPlugin) widgetCoverImage(artwork []byte) string {
	if len(artwork) == 0 {
		m.widgetCover.Store(nil)
		return ""
	}
	fingerprint := sha256.Sum256(artwork)
	if cached := m.widgetCover.Load(); cached != nil && cached.fingerprint == fingerprint {
		return cached.image
	}
	cover := &widgetCover{fingerprint: fingerprint}
	if thumbnail, ok := artworkThumbnail(artwork, 128, false); ok {
		cover.image = common.NewWoxImageBase64(thumbnail).String()
	}
	m.widgetCover.Store(cover)
	return cover.image
}

// GetWidgetSnapshots reads the active session once for all instances in this refresh.
func (m *MediaPlayerPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	info, err := m.retriever.GetCurrentMedia(ctx)
	if err != nil {
		return widget.GetWidgetSnapshotsResult{}, err
	}
	s := widget.Snapshot{}
	if info == nil {
		m.widgetCover.Store(nil)
		s.EmptyState = &widget.EmptyState{Title: "i18n:plugin_mediaplayer_no_media"}
	} else {
		s.Media = &widget.MediaData{}
		playing := info.State == PlaybackStatePlaying
		s.Media.Title, s.Media.Subtitle = info.Title, info.Artist
		if s.Media.Title == "" {
			s.Media.Title = info.AppName
		}
		s.Media.Cover = m.widgetCoverImage(info.Artwork)
		duration, position := max(0, info.Duration), max(0, info.Position)
		if duration > 0 {
			position = min(position, duration)
		}
		s.Media.Position = widget.Clock{ElapsedMs: position * 1000, DurationMs: duration * 1000, ObservedAtMs: time.Now().UnixMilli(), Running: playing}
		target := mediaWidgetTarget(info)
		action := func(command string) string {
			id := command + "/" + target
			s.Actions = append(s.Actions, widget.Action{Id: id, Title: "i18n:plugin_mediaplayer_" + command, PanelIconName: mediaCommandActionIconName(command)})
			return id
		}
		playPause := mediaControlPlay
		if playing {
			playPause = mediaControlPause
		}
		s.Media.PlayPauseActionId = action(playPause)
		s.Media.PreviousActionId = action(mediaControlPrevious)
		s.Media.NextActionId = action(mediaControlNext)
	}
	result := widget.GetWidgetSnapshotsResult{}
	for _, request := range option.Instances {
		if request.WidgetId == nowPlayingWidget {
			s.InstanceId = request.InstanceId
			result.Snapshots = append(result.Snapshots, s)
		}
	}
	return result, nil
}

// Persist the track identity in action IDs so a cold-start snapshot can't control a different track.
func mediaWidgetTarget(info *MediaInfo) string {
	key := sha256.Sum256([]byte(info.AppName + "\x00" + mediaTrackKey(info)))
	return fmt.Sprintf("%x", key[:16])
}

// RunWidgetAction resolves a cached transport button against the current media session.
func (m *MediaPlayerPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	command, target, ok := strings.Cut(option.ActionId, "/")
	if !ok || option.WidgetId != nowPlayingWidget {
		return widget.RunWidgetActionResult{}, nil
	}
	switch command {
	case mediaControlPlay, mediaControlPause, mediaControlPrevious, mediaControlNext:
	default:
		return widget.RunWidgetActionResult{}, nil
	}
	info, err := m.retriever.GetCurrentMedia(ctx)
	if err != nil || info == nil || mediaWidgetTarget(info) != target {
		return widget.RunWidgetActionResult{}, err
	}
	if err := m.retriever.ControlMedia(ctx, command); err != nil {
		return widget.RunWidgetActionResult{}, err
	}
	m.waitForWidgetTransport(ctx, command, target)
	return widget.RunWidgetActionResult{Success: true}, nil
}

// The host refreshes as soon as the action returns. Some players acknowledge the
// command before publishing playback state or the next track.
func (m *MediaPlayerPlugin) waitForWidgetTransport(ctx context.Context, command, previousTarget string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for delay := 100 * time.Millisecond; ctx.Err() == nil; delay = min(2*delay, 500*time.Millisecond) {
		current, err := m.retriever.GetCurrentMedia(ctx)
		if err == nil && current != nil {
			switch command {
			case mediaControlPlay:
				if current.State == PlaybackStatePlaying {
					return
				}
			case mediaControlPause:
				if current.State == PlaybackStatePaused || current.State == PlaybackStateStopped {
					return
				}
			case mediaControlPrevious, mediaControlNext:
				if mediaWidgetTarget(current) != previousTarget {
					return
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

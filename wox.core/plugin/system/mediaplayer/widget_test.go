package mediaplayer

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/synctest"
	"time"
	"wox/common/widget"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

type widgetRetriever struct {
	stubSystemMediaRetriever
	reads    int
	commands []string
}

func (r *widgetRetriever) GetCurrentMedia(context.Context) (*MediaInfo, error) {
	r.reads++
	return r.info, nil
}
func (r *widgetRetriever) ControlMedia(_ context.Context, cmd string) error {
	r.commands = append(r.commands, cmd)
	return nil
}

// The player accepts transport commands before publishing the updated media session.
type delayedMediaRetriever struct {
	widgetRetriever
	changedAt time.Time
	nextInfo  *MediaInfo
}

func (r *delayedMediaRetriever) ControlMedia(ctx context.Context, command string) error {
	r.changedAt = time.Now().Add(400 * time.Millisecond)
	return r.widgetRetriever.ControlMedia(ctx, command)
}

func (r *delayedMediaRetriever) GetCurrentMedia(ctx context.Context) (*MediaInfo, error) {
	if !r.changedAt.IsZero() && !time.Now().Before(r.changedAt) {
		return r.nextInfo, nil
	}
	if !r.changedAt.IsZero() && r.changedAt.Sub(time.Now()) < 200*time.Millisecond {
		return nil, nil
	}
	return r.widgetRetriever.GetCurrentMedia(ctx)
}

// Progress refreshes reuse the thumbnail, but late and missing artwork replace it.
func TestNowPlayingWidgetCoverRefresh(t *testing.T) {
	r := &widgetRetriever{}
	r.info = &MediaInfo{Title: "Track", Duration: 180}
	m := &MediaPlayerPlugin{retriever: r}
	read := func() *widget.MediaData {
		result, err := m.GetWidgetSnapshots(t.Context(), widget.GetWidgetSnapshotsOption{
			Instances: []widget.Request{{WidgetId: nowPlayingWidget}},
		})
		require.NoError(t, err)
		return result.Snapshots[0].Media
	}
	require.Empty(t, read().Cover)
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	require.NoError(t, png.Encode(&buf, img))
	r.info.Artwork = buf.Bytes()
	first := read().Cover
	require.NotEmpty(t, first)
	cached := m.widgetCover.Load()
	r.info.Position = 5
	next := read()
	require.Equal(t, int64(5000), next.Position.ElapsedMs)
	require.Equal(t, first, next.Cover)
	require.Same(t, cached, m.widgetCover.Load())
	buf.Reset()
	img.Set(0, 0, color.White)
	require.NoError(t, png.Encode(&buf, img))
	r.info.Artwork = buf.Bytes()
	require.NotEqual(t, first, read().Cover)
	r.info.Artwork = nil
	require.Empty(t, read().Cover)
	require.Nil(t, m.widgetCover.Load())
}

func TestNowPlayingWidgetRefreshAfterTrackChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		r := &delayedMediaRetriever{nextInfo: &MediaInfo{Title: "Track B", Artist: "Artist B", Duration: 180, State: PlaybackStatePlaying}}
		r.info = &MediaInfo{Title: "Track A", Artist: "Artist A", Duration: 240, Position: 20, State: PlaybackStatePlaying}
		m := &MediaPlayerPlugin{api: plugin.NewAPI(&plugin.Instance{}), retriever: r}
		request := widget.Request{InstanceId: "player", WidgetId: nowPlayingWidget}
		read := func(reason widget.Reason) widget.Snapshot {
			t.Helper()
			result, err := m.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{Reason: reason, Instances: []widget.Request{request}})
			require.NoError(t, err)
			require.Len(t, result.Snapshots, 1)
			return result.Snapshots[0]
		}
		before := read(widget.Open)
		result, err := m.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: request, ActionId: before.Media.NextActionId})
		require.NoError(t, err)
		require.True(t, result.Success)
		// The host requests a manual refresh as soon as RunWidgetAction succeeds.
		after := read(widget.Manual)
		require.Equal(t, "Track B", after.Media.Title)
		require.Equal(t, "Artist B", after.Media.Subtitle)
		require.Zero(t, after.Media.Position.ElapsedMs)
		require.Equal(t, int64(180000), after.Media.Position.DurationMs)
		require.NotEqual(t, before.Media.NextActionId, after.Media.NextActionId)
		require.Equal(t, []string{mediaControlNext}, r.commands)
		require.Less(t, time.Since(r.changedAt), time.Second)
	})
}

// The card button and the footer default action must agree on the first refresh after play or pause.
func TestNowPlayingWidgetRefreshAfterPlaybackChange(t *testing.T) {
	for _, tc := range []struct {
		command, nextAction string
		before, after       PlaybackState
	}{
		{mediaControlPlay, mediaControlPause, PlaybackStatePaused, PlaybackStatePlaying},
		{mediaControlPause, mediaControlPlay, PlaybackStatePlaying, PlaybackStatePaused},
	} {
		t.Run(tc.command, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()
				r := &delayedMediaRetriever{nextInfo: &MediaInfo{Title: "Track A", State: tc.after}}
				r.info = &MediaInfo{Title: "Track A", State: tc.before}
				m := &MediaPlayerPlugin{api: plugin.NewAPI(&plugin.Instance{}), retriever: r}
				req := widget.Request{InstanceId: "player", WidgetId: nowPlayingWidget}
				target := mediaWidgetTarget(r.info)
				result, err := m.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: tc.command + "/" + target})
				require.NoError(t, err)
				require.True(t, result.Success)
				fresh, err := m.GetWidgetSnapshots(ctx, widget.GetWidgetSnapshotsOption{Reason: widget.Manual, Instances: []widget.Request{req}})
				require.NoError(t, err)
				require.Len(t, fresh.Snapshots, 1)
				s := fresh.Snapshots[0]
				require.Equal(t, tc.after == PlaybackStatePlaying, s.Media.Position.Running)
				require.Equal(t, tc.nextAction+"/"+target, s.Media.PlayPauseActionId)
				require.Equal(t, s.Media.PlayPauseActionId, s.Actions[0].Id)
				require.Equal(t, "i18n:plugin_mediaplayer_"+tc.nextAction, s.Actions[0].Title)
				require.Equal(t, []string{tc.command}, r.commands)
				require.Less(t, time.Since(r.changedAt), time.Second)
			})
		})
	}
}

// A cached button must still address the track the user saw after a provider restart.
func TestNowPlayingWidgetProgressAndTransport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		r := &widgetRetriever{}
		m := &MediaPlayerPlugin{api: plugin.NewAPI(&plugin.Instance{}), retriever: r}
		md := m.GetMetadata()
		require.NoError(t, md.ValidateWidgets())
		opt := widget.GetWidgetSnapshotsOption{Instances: []widget.Request{{InstanceId: "left", WidgetId: nowPlayingWidget}, {InstanceId: "right", WidgetId: nowPlayingWidget}}}
		read := func() widget.Snapshot {
			t.Helper()
			before := r.reads
			res, err := m.GetWidgetSnapshots(ctx, opt)
			require.NoError(t, err)
			require.Equal(t, before+1, r.reads)
			require.Len(t, res.Snapshots, 2)
			require.NoError(t, res.Snapshots[0].Validate(widget.Media))
			require.Equal(t, "right", res.Snapshots[1].InstanceId)
			return res.Snapshots[0]
		}
		require.Empty(t, read().Actions)
		r.info = &MediaInfo{Title: "Track A", Artist: "Artist", AppName: "Player", Position: 2, Duration: 5, State: PlaybackStatePlaying}
		s := read()
		require.Equal(t, "Artist", s.Media.Subtitle)
		clock := s.Media.Position
		require.Equal(t, int64(3000), clock.Elapsed(time.UnixMilli(clock.ObservedAtMs+1000)))
		run := func(id string) bool {
			t.Helper()
			res, err := m.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: opt.Instances[0], ActionId: id})
			require.NoError(t, err)
			return res.Success
		}
		for _, id := range []string{s.Media.PlayPauseActionId, s.Media.PreviousActionId, s.Media.NextActionId} {
			require.True(t, run(id))
		}
		r.info.State = PlaybackStatePaused
		paused := read()
		require.False(t, paused.Media.Position.Running)
		require.True(t, run(paused.Media.PlayPauseActionId))
		r.info.Title = "Track B"
		require.False(t, run(s.Media.NextActionId))
		require.Equal(t, []string{"pause", "previous", "next", "play"}, r.commands)
	})
}

package mediaplayer

import (
	"context"
	"testing"
	"time"

	"wox/common"
	"wox/plugin"
)

func TestPlayPauseQueryStaysAvailableWithoutMedia(t *testing.T) {
	player := &MediaPlayerPlugin{retriever: &widgetRetriever{}}
	empty := player.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "media"})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_mediaplayer_no_media" {
		t.Fatalf("no media response = %+v", empty)
	}
	player.retriever = nil
	results := player.Query(context.Background(), plugin.Query{Type: plugin.QueryTypeInput, RawQuery: "playpause", Search: "playpause"}).Results
	if len(results) != 1 || results[0].IdentityKey != common.MediaPlayerToggleIdentity {
		t.Fatalf("results = %+v", results)
	}
	restored, err := player.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{Data: map[string]string{"command": "toggle"}})
	if err != nil || restored == nil || restored.IdentityKey != common.MediaPlayerToggleIdentity {
		t.Fatalf("restore = %+v %v", restored, err)
	}
}

func TestCloneMediaInfoCopiesArtwork(t *testing.T) {
	original := &MediaInfo{Title: "song", Artwork: []byte{1, 2, 3}}
	cloned := cloneMediaInfo(original)
	if cloned == original {
		t.Fatal("cloneMediaInfo returned the same pointer")
	}
	cloned.Artwork[0] = 9
	if original.Artwork[0] != 1 {
		t.Fatal("cloneMediaInfo did not copy artwork bytes")
	}
}

func TestSameMediaTrack(t *testing.T) {
	left := &MediaInfo{Title: "a", Artist: "b", Album: "c", AppBundleID: "app"}
	right := &MediaInfo{Title: "a", Artist: "b", Album: "c", AppBundleID: "app"}
	if !sameMediaTrack(left, right) {
		t.Fatal("expected matching tracks")
	}
	right.Artist = "other"
	if sameMediaTrack(left, right) {
		t.Fatal("expected different tracks")
	}
	if sameMediaTrack(left, nil) || sameMediaTrack(nil, left) {
		t.Fatal("nil should not match a track")
	}
	if !sameMediaTrack(nil, nil) {
		t.Fatal("two nil tracks should match")
	}
}

func TestAdvancePlaybackPosition(t *testing.T) {
	info := &MediaInfo{Position: 10, Duration: 12}
	advancePlaybackPosition(info, 2500*time.Millisecond)
	if info.Position != 12 {
		t.Fatalf("position=%d, want 12", info.Position)
	}

	info.Position = 3
	info.Duration = 0
	advancePlaybackPosition(info, time.Second)
	if info.Position != 4 {
		t.Fatalf("position=%d, want 4", info.Position)
	}
}

func TestPlaybackIndicatorFollowsSettingAndPlayerState(t *testing.T) {
	player := &MediaPlayerPlugin{}
	if player.GetMetadata().SettingDefinitions.ToMap()[showPlaybackIndicatorSetting] != "true" {
		t.Fatal("playback indicator setting must default to enabled")
	}
	if player.PlaybackIndicatorVisible(t.Context()) {
		t.Fatal("disabled indicator must skip the retriever")
	}
	retriever := &stubSystemMediaRetriever{}
	player.retriever = retriever
	player.playbackIndicatorEnabled.Store(true)
	for _, info := range []*MediaInfo{nil, {State: PlaybackStateStopped}, {State: PlaybackStatePaused}, {State: PlaybackStateUnknown}, {State: PlaybackStatePlaying}} {
		retriever.info = info
		if got := player.PlaybackIndicatorVisible(t.Context()); got != (info != nil && info.State == PlaybackStatePlaying) {
			t.Fatalf("indicator = %t for %+v", got, info)
		}
	}
}

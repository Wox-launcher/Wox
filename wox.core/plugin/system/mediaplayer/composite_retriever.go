package mediaplayer

import (
	"context"
	"wox/plugin"
	"wox/util/audio"
)

// compositeMediaRetriever prioritizes Wox's built-in AudioManager media session over the OS media retriever.
type compositeMediaRetriever struct {
	system MediaRetriever
}

func (c *compositeMediaRetriever) UpdateAPI(api plugin.API) {
	if c.system != nil {
		c.system.UpdateAPI(api)
	}
}

func (c *compositeMediaRetriever) GetCurrentMedia(ctx context.Context) (*MediaInfo, error) {
	if active := plugin.GetActiveMediaAudio(ctx); active != nil {
		state := PlaybackStateStopped
		switch active.State {
		case audio.StateConnecting, audio.StatePlaying:
			state = PlaybackStatePlaying
		case audio.StatePaused:
			state = PlaybackStatePaused
		}
		return &MediaInfo{
			Title:       active.Metadata.Title,
			Artist:      active.Metadata.Artist,
			Album:       active.Metadata.Album,
			Duration:    int64(active.DurationSeconds),
			Position:    int64(active.PositionSeconds),
			State:       state,
			AppName:     active.PluginName,
			AppBundleID: "wox.plugin." + active.PluginID,
			Artwork:     active.Artwork,
		}, nil
	}
	if c.system == nil {
		return nil, nil
	}
	return c.system.GetCurrentMedia(ctx)
}

func (c *compositeMediaRetriever) ControlMedia(ctx context.Context, command string) error {
	handled, err := plugin.ControlActiveMediaAudio(ctx, command)
	if handled {
		return err
	}
	if c.system == nil {
		return nil
	}
	return c.system.ControlMedia(ctx, command)
}

func (c *compositeMediaRetriever) TogglePlayPause(ctx context.Context) error {
	return c.ControlMedia(ctx, mediaControlToggle)
}

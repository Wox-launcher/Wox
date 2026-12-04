package sound

import (
	"context"
	"fmt"
	"os"
	"sync"
)

var (
	playbackMu     sync.Mutex
	playbackCancel context.CancelFunc
)

// PlayFile plays a local audio file asynchronously, cancelling any prior playback so
// rapid settings previews do not overlap.
func PlayFile(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("sound path is not a regular file")
	}

	playbackMu.Lock()
	if playbackCancel != nil {
		playbackCancel()
	}
	playCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	playbackCancel = cancel
	playbackMu.Unlock()

	if err := playFile(playCtx, path); err != nil {
		cancel()
		return err
	}
	return nil
}

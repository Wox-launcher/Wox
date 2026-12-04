//go:build linux

package sound

import (
	"context"
	"fmt"
	"os/exec"
	"time"
	"wox/util"
)

func playFile(ctx context.Context, path string) error {
	var playerPath string
	for _, candidate := range []string{"pw-play", "paplay", "aplay"} {
		if resolved, err := exec.LookPath(candidate); err == nil {
			playerPath = resolved
			break
		}
	}
	if playerPath == "" {
		return fmt.Errorf("no supported audio player found (pw-play, paplay, aplay)")
	}
	playCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cmd := exec.CommandContext(playCtx, playerPath, path)
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	util.Go(playCtx, "sound playback reap", func() {
		defer cancel()
		_ = cmd.Wait()
	})
	return nil
}

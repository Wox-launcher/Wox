//go:build darwin

package sound

import (
	"context"
	"fmt"
	"os/exec"
	"time"
	"wox/util"
)

func playFile(ctx context.Context, path string) error {
	afplayPath, err := exec.LookPath("afplay")
	if err != nil {
		return fmt.Errorf("afplay unavailable: %w", err)
	}
	playCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	cmd := exec.CommandContext(playCtx, afplayPath, path)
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

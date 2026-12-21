//go:build linux

package speech

import (
	"context"
	"os/exec"
)

type linuxBackend struct {
	ssip *ssipBackend
	cli  *cliBackend
}

func newPlatformBackend() Backend {
	b := &linuxBackend{
		ssip: newSSIPBackend(),
	}
	if bin := findLinuxSpeechCLI(); bin != "" {
		b.cli = newCLIBackend(bin)
	}
	return b
}

func findLinuxSpeechCLI() string {
	for _, name := range []string{"espeak-ng", "espeak"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func (b *linuxBackend) activeBackend() Backend {
	if b.ssip != nil && b.ssip.Supported() {
		return b.ssip
	}
	if b.cli != nil && b.cli.Supported() {
		return b.cli
	}
	return nil
}

func (b *linuxBackend) Supported() bool {
	return b.activeBackend() != nil
}

func (b *linuxBackend) ListVoices(ctx context.Context, languagePrefix string) ([]Voice, error) {
	active := b.activeBackend()
	if active == nil {
		return nil, ErrUnsupported
	}
	return active.ListVoices(ctx, languagePrefix)
}

func (b *linuxBackend) Speak(ctx context.Context, taskID string, opts SpeakOptions, cb Callbacks) error {
	active := b.activeBackend()
	if active == nil {
		return ErrUnsupported
	}
	return active.Speak(ctx, taskID, opts, cb)
}

func (b *linuxBackend) Stop(ctx context.Context, taskID string) error {
	active := b.activeBackend()
	if active == nil {
		return nil
	}
	return active.Stop(ctx, taskID)
}

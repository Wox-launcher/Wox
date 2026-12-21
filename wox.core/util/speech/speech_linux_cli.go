//go:build linux

package speech

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"sync"
)

type cliBackend struct {
	bin string

	mu     sync.Mutex
	active *cliTask
}

type cliTask struct {
	id     string
	cancel context.CancelFunc
}

func newCLIBackend(bin string) *cliBackend {
	return &cliBackend{bin: bin}
}

func (b *cliBackend) Supported() bool {
	return b.bin != ""
}

func (b *cliBackend) ListVoices(ctx context.Context, languagePrefix string) ([]Voice, error) {
	if b.bin == "" {
		return nil, ErrUnsupported
	}
	out, err := exec.CommandContext(ctx, b.bin, "--voices").Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(out), "\n")
	voices := make([]Voice, 0, len(lines))
	for i, line := range lines {
		if i == 0 {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		voices = append(voices, Voice{
			ID:       fields[3],
			Name:     fields[3],
			Language: fields[1],
			Gender:   fields[2],
		})
	}
	return filterVoicesByLanguage(voices, languagePrefix), nil
}

func (b *cliBackend) Speak(_ context.Context, taskID string, opts SpeakOptions, cb Callbacks) error {
	if b.bin == "" {
		return ErrUnsupported
	}
	opts = normalizeOptions(opts)
	args := make([]string, 0, 10)
	if opts.Voice != "" {
		args = append(args, "-v", opts.Voice)
	} else if opts.Language != "" {
		args = append(args, "-v", opts.Language)
	}
	speed := max(80, min(450, int(math.Round(175.0*opts.Rate))))
	pitch := max(0, min(99, int(math.Round(50.0*opts.Pitch))))
	amp := max(0, min(200, int(math.Round(100.0*opts.Volume))))
	args = append(args, "-s", fmt.Sprintf("%d", speed), "-p", fmt.Sprintf("%d", pitch), "-a", fmt.Sprintf("%d", amp), opts.Text)

	taskCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(taskCtx, b.bin, args...)
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	task := &cliTask{id: taskID, cancel: cancel}
	b.mu.Lock()
	prev := b.active
	b.active = task
	b.mu.Unlock()
	if prev != nil {
		prev.cancel()
	}
	if cb.OnEvent != nil {
		cb.OnEvent(EventStarted, "")
	}
	go func() {
		err := cmd.Wait()
		cancel()
		b.mu.Lock()
		if b.active == task {
			b.active = nil
		}
		b.mu.Unlock()
		if cb.OnEvent == nil {
			return
		}
		if taskCtx.Err() != nil {
			cb.OnEvent(EventCanceled, "")
		} else if err != nil {
			cb.OnEvent(EventFailed, err.Error())
		} else {
			cb.OnEvent(EventCompleted, "")
		}
	}()
	return nil
}

func (b *cliBackend) Stop(_ context.Context, taskID string) error {
	b.mu.Lock()
	task := b.active
	if task == nil || (taskID != "" && task.id != taskID) {
		b.mu.Unlock()
		return nil
	}
	b.active = nil
	b.mu.Unlock()
	task.cancel()
	return nil
}

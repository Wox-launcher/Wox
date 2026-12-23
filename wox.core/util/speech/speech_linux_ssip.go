//go:build linux

package speech

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ssipBackend talks directly to speech-dispatcher over its plain-text Unix socket
// protocol (SSIP), requiring no CGo or libspeechd dependency on Linux.
type ssipBackend struct {
	socketPath string

	mu     sync.Mutex
	active *ssipTask
}

type ssipTask struct {
	id     string
	conn   net.Conn
	cancel context.CancelFunc
}

func newSSIPBackend() *ssipBackend {
	return &ssipBackend{socketPath: resolveSSIPSocketPath()}
}

func resolveSSIPSocketPath() string {
	if addr := strings.TrimSpace(os.Getenv("SPEECHD_ADDRESS")); strings.HasPrefix(addr, "unix_socket:") {
		return strings.TrimPrefix(addr, "unix_socket:")
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); xdg != "" {
		return filepath.Join(xdg, "speech-dispatcher", "speechd.sock")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".cache", "speech-dispatcher", "speechd.sock")
	}
	return ""
}

func (b *ssipBackend) Supported() bool {
	if b.socketPath == "" {
		return false
	}
	info, err := os.Stat(b.socketPath)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func (b *ssipBackend) dial(ctx context.Context) (net.Conn, *bufio.Reader, error) {
	if b.socketPath == "" {
		return nil, nil, ErrUnsupported
	}
	var d net.Dialer
	d.Timeout = 2 * time.Second
	conn, err := d.DialContext(ctx, "unix", b.socketPath)
	if err != nil {
		return nil, nil, err
	}
	return conn, bufio.NewReader(conn), nil
}

func ssipSendCommand(conn net.Conn, reader *bufio.Reader, cmd string) (code string, lines []string, err error) {
	if _, err = fmt.Fprintf(conn, "%s\r\n", cmd); err != nil {
		return "", nil, err
	}
	for {
		line, rErr := reader.ReadString('\n')
		if rErr != nil {
			return "", lines, rErr
		}
		line = strings.TrimRight(line, "\r\n")
		if len(line) < 4 {
			continue
		}
		code = line[:3]
		sep := line[3]
		payload := line[4:]
		if sep == '-' {
			lines = append(lines, payload)
			continue
		}
		if sep == ' ' {
			return code, lines, nil
		}
	}
}

func (b *ssipBackend) ListVoices(ctx context.Context, languagePrefix string) ([]Voice, error) {
	conn, reader, err := b.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	_, _, _ = ssipSendCommand(conn, reader, "SET SELF CLIENT_NAME wox:wox:list")
	code, lines, err := ssipSendCommand(conn, reader, "LIST SYNTHESIS_VOICES")
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(code, "2") {
		return []Voice{}, nil
	}
	voices := make([]Voice, 0, len(lines))
	for _, line := range lines {
		parts := strings.Split(line, "\t")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		name := strings.TrimSpace(parts[0])
		lang := ""
		if len(parts) >= 2 {
			lang = strings.TrimSpace(parts[1])
		}
		voices = append(voices, Voice{
			ID:       name,
			Name:     name,
			Language: lang,
		})
	}
	return filterVoicesByLanguage(voices, languagePrefix), nil
}

func (b *ssipBackend) Speak(ctx context.Context, taskID string, opts SpeakOptions, cb Callbacks) error {
	opts = normalizeOptions(opts)
	conn, reader, err := b.dial(ctx)
	if err != nil {
		return err
	}

	_, _, _ = ssipSendCommand(conn, reader, "SET SELF CLIENT_NAME wox:wox:speak")
	_, _, _ = ssipSendCommand(conn, reader, "SET SELF NOTIFICATION ALL ON")
	if opts.Language != "" {
		_, _, _ = ssipSendCommand(conn, reader, "SET SELF LANGUAGE "+opts.Language)
	}
	if opts.Voice != "" {
		_, _, _ = ssipSendCommand(conn, reader, "SET SELF SYNTHESIS_VOICE "+opts.Voice)
	}
	ssipRate := max(-100, min(100, int(math.Round((opts.Rate-1.0)*100.0))))
	_, _, _ = ssipSendCommand(conn, reader, fmt.Sprintf("SET SELF RATE %d", ssipRate))
	ssipPitch := max(-100, min(100, int(math.Round((opts.Pitch-1.0)*100.0))))
	_, _, _ = ssipSendCommand(conn, reader, fmt.Sprintf("SET SELF PITCH %d", ssipPitch))
	ssipVol := max(-100, min(100, int(math.Round(opts.Volume*200.0-100.0))))
	_, _, _ = ssipSendCommand(conn, reader, fmt.Sprintf("SET SELF VOLUME %d", ssipVol))

	code, _, err := ssipSendCommand(conn, reader, "SPEAK")
	if err != nil || !strings.HasPrefix(code, "2") {
		_ = conn.Close()
		if err != nil {
			return err
		}
		return fmt.Errorf("speech: SSIP SPEAK rejected with code %s", code)
	}
	// Escape lines starting with '.' per SSIP dot-stuffing rules.
	escaped := strings.ReplaceAll(strings.ReplaceAll(opts.Text, "\r\n", "\n"), "\n.", "\n..")
	if strings.HasPrefix(escaped, ".") {
		escaped = "." + escaped
	}
	if _, err := fmt.Fprintf(conn, "%s\r\n.\r\n", escaped); err != nil {
		_ = conn.Close()
		return err
	}

	taskCtx, cancel := context.WithCancel(context.Background())
	task := &ssipTask{id: taskID, conn: conn, cancel: cancel}
	b.mu.Lock()
	prev := b.active
	b.active = task
	b.mu.Unlock()
	if prev != nil {
		prev.cancel()
		_ = prev.conn.Close()
	}

	go func() {
		defer func() {
			_ = conn.Close()
			b.mu.Lock()
			if b.active == task {
				b.active = nil
			}
			b.mu.Unlock()
		}()
		terminalSent := false
		emit := func(ev EventType, msg string) {
			if ev.IsTerminal() {
				if terminalSent {
					return
				}
				terminalSent = true
			}
			if cb.OnEvent != nil {
				cb.OnEvent(ev, msg)
			}
		}
		for {
			if taskCtx.Err() != nil {
				emit(EventCanceled, "")
				return
			}
			line, rErr := reader.ReadString('\n')
			if rErr != nil {
				if taskCtx.Err() != nil {
					emit(EventCanceled, "")
				} else {
					emit(EventFailed, rErr.Error())
				}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if strings.HasPrefix(line, "701") {
				emit(EventStarted, "")
			} else if strings.HasPrefix(line, "702") {
				emit(EventCompleted, "")
				return
			} else if strings.HasPrefix(line, "703") {
				emit(EventCanceled, "")
				return
			}
		}
	}()
	return nil
}

func (b *ssipBackend) Stop(_ context.Context, taskID string) error {
	b.mu.Lock()
	task := b.active
	if task == nil || (taskID != "" && task.id != taskID) {
		b.mu.Unlock()
		return nil
	}
	b.active = nil
	b.mu.Unlock()
	_, _ = fmt.Fprintf(task.conn, "CANCEL ALL\r\n")
	task.cancel()
	_ = task.conn.Close()
	return nil
}

package interactive

import (
	"bytes"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

const (
	FocusActionID = "focus-interactive-shell"
)

// PreviewMode identifies what kind of Ghostty viewport a Shell result displays.
type PreviewMode string

const (
	PreviewModeInteractive PreviewMode = "interactive"
	PreviewModeSession     PreviewMode = "session"
	PreviewModeHistory     PreviewMode = "history"
	PreviewModeStatic      PreviewMode = "static"
)

// CommandRecord describes a single command executed inside an interactive shell.
type CommandRecord struct {
	ID        string
	Command   string
	Directory string
	StartedAt time.Time
}

// InteractiveHooks receives per-command lifecycle events from an interactive PTY.
type InteractiveHooks struct {
	OnCommandStart  func(CommandRecord)
	OnCommandFinish func(record CommandRecord, exitCode int, vtOutput string)
	OnDirectory     func(dir string)
}

// CommandHooks receives lifecycle events from a single-command PTY.
type CommandHooks struct {
	OnOutput func(vtOutput string, plainOutput string)
	OnExit   func(exitCode int, killed bool, vtOutput string, plainOutput string, err error)
}

// commandTracker consumes shell-reported OSC 633 boundaries per command without inspecting terminal input.
type commandTracker struct {
	prefix     string
	pending    []byte
	cwd        string
	current    *CommandRecord
	hasRun     bool
	onBegin    func()
	readOutput func() string
	hooks      InteractiveHooks
}

// observe writes bytes before each marker so capture uses the cursor at that boundary.
func (t *commandTracker) observe(output []byte, write func([]byte) bool) bool {
	const maxPayload = 16 * 1024
	stream := output
	if len(t.pending) != 0 {
		stream = append(t.pending, output...)
		t.pending = nil
	}
	prefix := []byte(t.prefix)
	for {
		index := bytes.Index(stream, prefix)
		if index < 0 {
			tail := max(0, len(stream)-len(prefix)+1)
			if i := bytes.LastIndexByte(stream[tail:], '\x1b'); i >= 0 && bytes.HasPrefix(prefix, stream[tail+i:]) {
				t.pending = bytes.Clone(stream[tail+i:])
				stream = stream[:tail+i]
			}
			return write(stream)
		}
		if !write(stream[:index]) {
			return false
		}
		body := stream[index+len(prefix):]
		end, terminator := bytes.IndexByte(body, '\a'), 1
		if st := bytes.Index(body, []byte("\x1b\\")); st >= 0 && (end < 0 || st < end) {
			end, terminator = st, 2
		}
		if end < 0 {
			if len(body) <= maxPayload {
				t.pending = bytes.Clone(stream[index:])
				return true
			}
			return write(stream[index:])
		}
		if end <= maxPayload {
			kind, value, _ := strings.Cut(string(body[:end]), ";")
			switch kind {
			case "cwd":
				if dir := strings.TrimSpace(value); dir != "" && strings.IndexFunc(dir, unicode.IsControl) < 0 {
					t.cwd = dir
					if t.hooks.OnDirectory != nil {
						t.hooks.OnDirectory(dir)
					}
				}
			case "start":
				if text := strings.TrimSpace(value); text != "" && strings.IndexFunc(text, unicode.IsControl) < 0 {
					t.finish(-1)
					record := CommandRecord{
						ID:        uuid.NewString(),
						Command:   text,
						Directory: t.cwd,
						StartedAt: time.Now(),
					}
					t.current = &record
					t.hasRun = true
					if t.onBegin != nil {
						t.onBegin()
					}
					if t.hooks.OnCommandStart != nil {
						t.hooks.OnCommandStart(record)
					}
				}
			case "end":
				if status, err := strconv.Atoi(value); err == nil {
					t.finish(status)
				}
			}
		}
		stream = body[end+terminator:]
	}
}

func (t *commandTracker) finish(exitCode int) {
	if t.current == nil {
		return
	}
	record := *t.current
	t.current = nil
	var vtOutput string
	if t.readOutput != nil {
		vtOutput = t.readOutput()
	}
	if t.hooks.OnCommandFinish != nil {
		t.hooks.OnCommandFinish(record, exitCode, vtOutput)
	}
}

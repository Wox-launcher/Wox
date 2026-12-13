package interactive

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/util"
)

const (
	MaxColumns = 240
	MaxRows    = 100
	MaxPaste   = 64 * 1024
)

// Options is serialized into WoxPreviewTypeShell PreviewData and used to open or start a Ghostty viewport.
type Options struct {
	Mode        PreviewMode `json:"mode,omitempty"`
	SessionID   string      `json:"session_id,omitempty"`
	HistoryID   string      `json:"history_id,omitempty"`
	Interpreter string      `json:"interpreter,omitempty"`
	Directory   string      `json:"directory,omitempty"`
	Command     string      `json:"command,omitempty"`
	Status      string      `json:"status,omitempty"`
	Text        string      `json:"text,omitempty"`
}

type Size struct {
	Columns, Rows                     int
	CellWidthPixels, CellHeightPixels int
}

type Cell struct {
	Text                   string
	Foreground, Background uint32 // RGBA, with zero denoting the theme default.
	Wide, Continuation     bool
	Bold, Italic, Inverse  bool
	Underline              bool
	SearchMatch            uint8 // 0 = none, 1 = match, 2 = active selected match
}

// Frame is an immutable, row-major snapshot. It remains readable after the process exits.
type Frame struct {
	Size                    Size
	Cells                   []Cell
	CursorColumn, CursorRow int
	CursorVisible           bool
	PasteBlocked            bool
	Exited                  bool
	ReadOnly                bool
	Status                  string
	ExitCode                int
	Err                     error
	FullText                string
	SearchTotal             int
	SearchIndex             int
}

type Key struct {
	Name             string
	Shift, Ctrl, Alt bool
	Repeat           bool
}

type input struct {
	text         string
	key          Key
	paste        bool
	scroll       int
	search       bool
	searchNeedle string
	searchCase   bool
	searchDelta  int
	searchMove   bool
	// fullTextReply asks the run loop, which owns the emulator, for the plain scrollback text.
	fullTextReply chan string
}

type transport struct {
	output *os.File
	input  io.WriteCloser
	resize func(Size) error
	wait   func() (int, error)
	stop   func(canceled bool)
}

type emulator interface {
	close()
	write([]byte) []byte
	key(Key) []byte
	paste(string) ([]byte, bool)
	resize(Size) error
	scroll(int)
	scrollBottom()
	snapshot(Size) Frame
	beginCommand()
	commandOutput() string
	screenText(vtFormat bool) string
	search(needle string, caseSensitive bool)
	moveSearch(delta int)
}

// Session owns one Ghostty emulator and optional PTY. It supports live interactive shells,
// isolated single-command runs, and lightweight read-only replay viewports.
type Session struct {
	mode        PreviewMode
	interpreter string
	directory   atomic.Value // string
	hasRan      atomic.Bool

	cancel   context.CancelFunc
	ctx      context.Context
	stopProc func()
	killed   atomic.Bool
	exited   atomic.Bool

	input   chan input
	sizes   atomic.Pointer[Size]
	resized chan struct{}
	frame   atomic.Pointer[Frame]
	done    chan struct{}

	// staticModel is used by read-only replay sessions that do not own a PTY goroutine.
	staticMu     sync.Mutex
	staticModel  emulator
	staticSize   Size
	staticStatus string
	staticClosed bool

	listenerSeq atomic.Uint64
	listeners   *util.HashMap[uint64, chan struct{}]
}

// StartInteractive starts a persistent interactive shell PTY with per-command OSC 633 tracking.
func StartInteractive(ctx context.Context, options Options, size Size, hooks InteractiveHooks) (*Session, error) {
	options.Command = ""
	return startPTY(ctx, PreviewModeInteractive, options, size, hooks, CommandHooks{})
}

// StartCommand starts a single command inside its own PTY so ANSI output and interactive stdin work natively.
func StartCommand(ctx context.Context, options Options, size Size, hooks CommandHooks) (*Session, error) {
	if strings.TrimSpace(options.Command) == "" {
		return nil, errors.New("shell command is required")
	}
	return startPTY(ctx, PreviewModeSession, options, size, InteractiveHooks{}, hooks)
}

func startPTY(ctx context.Context, mode PreviewMode, options Options, size Size, interactiveHooks InteractiveHooks, commandHooks CommandHooks) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !size.valid() {
		size = DefaultSize()
	}
	model, err := newEmulator(size)
	if err != nil {
		return nil, err
	}
	token := rand.Text()
	pty, err := openPTY(options, size, token)
	if err != nil {
		model.close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	procCtx, procCancel := context.WithCancel(ctx)
	s := &Session{
		mode:        mode,
		interpreter: options.Interpreter,
		cancel:      cancel,
		ctx:         ctx,
		stopProc:    procCancel,
		input:       make(chan input, 64),
		resized:     make(chan struct{}, 1),
		done:        make(chan struct{}),
		listeners:   util.NewHashMap[uint64, chan struct{}](),
	}
	s.directory.Store(options.Directory)

	var commands commandTracker
	if mode == PreviewModeInteractive {
		commands = commandTracker{
			prefix:     "\x1b]633;Wox;" + token + ";",
			cwd:        options.Directory,
			onBegin:    model.beginCommand,
			readOutput: model.commandOutput,
			hooks: InteractiveHooks{
				OnDirectory: func(dir string) {
					s.directory.Store(dir)
					if interactiveHooks.OnDirectory != nil {
						interactiveHooks.OnDirectory(dir)
					}
				},
				OnCommandStart: func(record CommandRecord) {
					s.hasRan.Store(true)
					if interactiveHooks.OnCommandStart != nil {
						interactiveHooks.OnCommandStart(record)
					}
				},
				OnCommandFinish: interactiveHooks.OnCommandFinish,
			},
		}
	}

	go s.run(procCtx, pty, model, size, commands, commandHooks)
	return s, nil
}

// NewStatic creates a read-only Ghostty replay session for history or idle command previews without spawning a process.
func NewStatic(text string, status string, size Size) (*Session, error) {
	if !size.valid() {
		size = DefaultSize()
	}
	model, err := newStaticEmulator(size)
	if err != nil {
		return nil, err
	}
	if text != "" {
		model.write([]byte(normalizeReplayNewlines(text)))
	}
	s := &Session{
		mode:         PreviewModeStatic,
		staticModel:  model,
		staticSize:   size,
		staticStatus: status,
		done:         make(chan struct{}),
		listeners:    util.NewHashMap[uint64, chan struct{}](),
	}
	s.exited.Store(true)
	frame := model.snapshot(size)
	frame.FullText = model.screenText(false)
	frame.Exited = true
	frame.ReadOnly = true
	frame.Status = status
	s.frame.Store(&frame)
	return s, nil
}

// DefaultSize returns a sensible fallback grid when the UI has not measured the viewport yet.
func DefaultSize() Size {
	return Size{Columns: 80, Rows: 24, CellWidthPixels: 8, CellHeightPixels: 18}
}

func (s *Session) Mode() PreviewMode        { return s.mode }
func (s *Session) Interpreter() string      { return s.interpreter }
func (s *Session) HasExecutedCommand() bool { return s.hasRan.Load() }
func (s *Session) Exited() bool             { return s.exited.Load() }
func (s *Session) Frame() *Frame            { return s.frame.Load() }
func (s *Session) Done() <-chan struct{}    { return s.done }

func (s *Session) Directory() string {
	dir, _ := s.directory.Load().(string)
	return dir
}

// Subscribe registers a non-blocking update notification channel for one UI viewer.
func (s *Session) Subscribe() (<-chan struct{}, func()) {
	id := s.listenerSeq.Add(1)
	ch := make(chan struct{}, 1)
	s.listeners.Store(id, ch)
	return ch, func() {
		s.listeners.Delete(id)
	}
}

func (s *Session) notifyListeners() {
	s.listeners.Range(func(_ uint64, ch chan struct{}) bool {
		select {
		case ch <- struct{}{}:
		default:
		}
		return true
	})
}

// Stop kills a running PTY process while keeping the session and its final frame readable.
func (s *Session) Stop() bool {
	if s.staticModel != nil || s.exited.Load() || s.stopProc == nil {
		return false
	}
	s.killed.Store(true)
	s.stopProc()
	return true
}

// Close tears down the session, stops any running process, and releases emulator resources.
func (s *Session) Close() {
	if s.staticModel != nil {
		s.staticMu.Lock()
		if !s.staticClosed {
			s.staticClosed = true
			s.staticModel.close()
			close(s.done)
		}
		s.staticMu.Unlock()
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
}

// FullText returns the plain text of the whole scrollback and screen. Live frames only carry the
// viewport text, so callers that need history (Select All, copy) ask for it here.
func (s *Session) FullText() string {
	fallback := func() string {
		if frame := s.Frame(); frame != nil {
			return frame.FullText
		}
		return ""
	}
	if s.staticModel != nil || s.exited.Load() {
		return fallback()
	}
	reply := make(chan string, 1)
	timeout := time.NewTimer(200 * time.Millisecond)
	defer timeout.Stop()
	select {
	case s.input <- input{fullTextReply: reply}:
	case <-s.ctx.Done():
		return fallback()
	case <-s.done:
		return fallback()
	case <-timeout.C:
		return fallback()
	}
	select {
	case text := <-reply:
		return text
	case <-s.ctx.Done():
	case <-s.done:
	case <-timeout.C:
	}
	return fallback()
}

// viewportPlainText joins the visible cells row by row, skipping wide-glyph continuation cells
// and trimming each row's trailing blanks, matching how terminal text is copied.
func viewportPlainText(cells []Cell, columns int) string {
	if columns <= 0 || len(cells) == 0 {
		return ""
	}
	var text, line strings.Builder
	for index, cell := range cells {
		if index > 0 && index%columns == 0 {
			text.WriteString(strings.TrimRight(line.String(), " "))
			text.WriteByte('\n')
			line.Reset()
		}
		if cell.Continuation {
			continue
		}
		if cell.Text == "" {
			line.WriteByte(' ')
		} else {
			line.WriteString(cell.Text)
		}
	}
	text.WriteString(strings.TrimRight(line.String(), " "))
	return strings.TrimRight(text.String(), "\n")
}

func (s *Session) Text(text string) bool {
	if s.staticModel != nil || s.exited.Load() {
		return false
	}
	return s.send(input{text: text})
}

func (s *Session) Key(key Key) bool {
	if s.staticModel != nil || s.exited.Load() {
		return false
	}
	return s.send(input{key: key})
}

func (s *Session) Paste(text string) bool {
	if s.staticModel != nil || s.exited.Load() {
		return false
	}
	return len(text) <= MaxPaste && s.send(input{text: text, paste: true})
}

func (s *Session) Scroll(rows int) bool {
	if s.staticModel != nil {
		s.staticMu.Lock()
		defer s.staticMu.Unlock()
		if s.staticClosed {
			return false
		}
		s.staticModel.scroll(rows)
		s.publishStaticLocked()
		return true
	}
	return s.send(input{scroll: rows})
}

// Search updates the Ghostty search needle and scrolls to the first match.
func (s *Session) Search(needle string, caseSensitive bool) {
	if s.staticModel != nil {
		s.staticMu.Lock()
		defer s.staticMu.Unlock()
		if s.staticClosed {
			return
		}
		s.staticModel.search(needle, caseSensitive)
		s.publishStaticLocked()
		return
	}
	_ = s.send(input{search: true, searchNeedle: needle, searchCase: caseSensitive})
}

// MoveSearch steps to the next (+1) or previous (-1) search match.
func (s *Session) MoveSearch(delta int) {
	if s.staticModel != nil {
		s.staticMu.Lock()
		defer s.staticMu.Unlock()
		if s.staticClosed {
			return
		}
		s.staticModel.moveSearch(delta)
		s.publishStaticLocked()
		return
	}
	_ = s.send(input{searchMove: true, searchDelta: delta})
}

// Resize replaces the pending size, keeping native layout changes off the UI event loop.
func (s *Session) Resize(size Size) {
	if !size.valid() {
		return
	}
	if s.staticModel != nil {
		s.staticMu.Lock()
		defer s.staticMu.Unlock()
		if s.staticClosed || s.staticSize == size {
			return
		}
		if err := s.staticModel.resize(size); err == nil {
			s.staticSize = size
			s.publishStaticLocked()
		}
		return
	}
	s.sizes.Store(&size)
	select {
	case s.resized <- struct{}{}:
	default:
	}
}

func (s *Session) publishStaticLocked() {
	frame := s.staticModel.snapshot(s.staticSize)
	frame.FullText = s.staticModel.screenText(false)
	frame.Exited = true
	frame.ReadOnly = true
	frame.Status = s.staticStatus
	s.frame.Store(&frame)
	s.notifyListeners()
}

func (size Size) valid() bool {
	return size.Columns >= 1 && size.Columns <= MaxColumns && size.Rows >= 1 && size.Rows <= MaxRows &&
		size.CellWidthPixels >= 1 && size.CellWidthPixels <= 65535/size.Columns &&
		size.CellHeightPixels >= 1 && size.CellHeightPixels <= 65535/size.Rows
}

func (s *Session) send(value input) bool {
	select {
	case <-s.ctx.Done():
		return false
	default:
	}
	select {
	case s.input <- value:
		return true
	default:
		return false
	}
}

func (s *Session) publish(frame Frame) {
	s.frame.Store(&frame)
	s.notifyListeners()
}

type exitResult struct {
	code int
	err  error
}

// run serializes all libghostty calls on one goroutine. After the PTY exits, the emulator stays alive
// so the user can keep scrolling, searching, resizing, and copying finished output until Close().
func (s *Session) run(procCtx context.Context, pty transport, model emulator, size Size, commands commandTracker, commandHooks CommandHooks) {
	defer close(s.done)
	defer model.close()

	output := make(chan []byte, 16)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		defer close(output)
		defer pty.output.Close()
		var buffer [16 * 1024]byte
		for {
			count, err := pty.output.Read(buffer[:])
			if count > 0 {
				select {
				case output <- append([]byte(nil), buffer[:count]...):
				case <-s.ctx.Done():
				}
			}
			if err != nil {
				return
			}
		}
	}()

	writes := make(chan []byte, 64)
	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		for {
			select {
			case <-procCtx.Done():
				return
			case data := <-writes:
				if _, err := pty.input.Write(data); err != nil {
					return
				}
			}
		}
	}()

	exitedCh := make(chan exitResult, 1)
	go func() {
		code, err := pty.wait()
		exitedCh <- exitResult{code: code, err: err}
	}()
	resultCh := make(chan exitResult, 1)
	cleaned := make(chan struct{})
	go func() {
		defer close(cleaned)
		var res exitResult
		select {
		case res = <-exitedCh:
			pty.stop(false)
		case <-procCtx.Done():
			pty.stop(true)
			res = <-exitedCh
		}
		<-readDone
		_ = pty.input.Close()
		resultCh <- res
	}()
	defer func() {
		s.stopProc()
		<-cleaned
		<-writeDone
	}()

	status := "running"
	exitCode := 0
	var exitErr error
	procExited := false

	publishFrame := func(frame Frame) {
		frame.Exited = procExited
		frame.Status = status
		frame.ExitCode = exitCode
		frame.Err = exitErr
		s.publish(frame)
	}
	writePTY := func(data []byte) bool {
		if len(data) == 0 || procExited {
			return true
		}
		select {
		case writes <- data:
			return true
		default:
			s.stopProc()
			return false
		}
	}

	publishFrame(model.snapshot(size))
	ticker := time.NewTicker(time.Second / 60)
	defer ticker.Stop()
	outputFlushTicker := time.NewTicker(500 * time.Millisecond)
	defer outputFlushTicker.Stop()

	dirty := false
	outputDirty := false
	scrolled := false
	activeOutput := output

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if dirty {
				publishFrame(model.snapshot(size))
				dirty = false
			}
		case <-outputFlushTicker.C:
			if outputDirty && !procExited && commandHooks.OnOutput != nil {
				outputDirty = false
				commandHooks.OnOutput(model.screenText(true), model.screenText(false))
			}
		case bytes, ok := <-activeOutput:
			if !ok {
				activeOutput = nil
				procExited = true
				s.exited.Store(true)
				res := <-resultCh
				killed := s.killed.Load()
				if killed {
					status = "killed"
					exitCode = -1
				} else if res.err != nil {
					status = "failed"
					exitCode = res.code
					if exitCode == 0 {
						exitCode = 1
					}
					exitErr = res.err
				} else {
					status = "completed"
					exitCode = 0
				}
				if s.mode == PreviewModeInteractive {
					commands.finish(exitCode)
				}
				frame := model.snapshot(size)
				// Live frames carry only the viewport text; the finished frame keeps the whole scrollback.
				frame.FullText = model.screenText(false)
				publishFrame(frame)
				dirty = false
				if commandHooks.OnExit != nil {
					commandHooks.OnExit(exitCode, killed, model.screenText(true), frame.FullText, exitErr)
				}
				continue
			}
			if s.mode == PreviewModeInteractive {
				if !commands.observe(bytes, func(segment []byte) bool { return writePTY(model.write(segment)) }) {
					return
				}
			} else {
				if !writePTY(model.write(bytes)) {
					return
				}
				outputDirty = true
			}
			dirty = true
		case <-s.resized:
			next := *s.sizes.Load()
			if next != size {
				if !procExited {
					_ = pty.resize(next)
				}
				if err := model.resize(next); err == nil {
					size = next
					publishFrame(model.snapshot(size))
					dirty = false
				}
			}
		case value := <-s.input:
			switch {
			case value.fullTextReply != nil:
				value.fullTextReply <- model.screenText(false)
			case value.search:
				model.search(value.searchNeedle, value.searchCase)
				publishFrame(model.snapshot(size))
				dirty = false
			case value.searchMove:
				model.moveSearch(value.searchDelta)
				publishFrame(model.snapshot(size))
				dirty = false
			case value.scroll != 0:
				model.scroll(value.scroll)
				scrolled = true
				publishFrame(model.snapshot(size))
				dirty = false
			case procExited:
				// Ignore PTY input after exit while still handling scroll/search/resize above.
			case value.paste:
				data, safe := model.paste(value.text)
				if !safe {
					frame := model.snapshot(size)
					frame.PasteBlocked = true
					publishFrame(frame)
					dirty = false
				} else {
					if scrolled && len(data) != 0 {
						model.scrollBottom()
						scrolled = false
						dirty = true
					}
					if !writePTY(data) {
						return
					}
				}
			case value.key.Name != "":
				data := model.key(value.key)
				if scrolled && len(data) != 0 {
					model.scrollBottom()
					scrolled = false
					dirty = true
				}
				if !writePTY(data) {
					return
				}
			default:
				data := []byte(value.text)
				if scrolled && len(data) != 0 {
					model.scrollBottom()
					scrolled = false
					dirty = true
				}
				if !writePTY(data) {
					return
				}
			}
		}
	}
}

// normalizeReplayNewlines converts lone LF into CRLF so saved VT/plain output renders left-aligned in Ghostty.
func normalizeReplayNewlines(text string) string {
	if !strings.Contains(text, "\n") {
		return text
	}
	var b strings.Builder
	b.Grow(len(text) + strings.Count(text, "\n"))
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' && (i == 0 || text[i-1] != '\r') {
			b.WriteByte('\r')
		}
		b.WriteByte(text[i])
	}
	return b.String()
}

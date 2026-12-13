//go:build wox_ghostty && cgo

package interactive

import (
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

var testSize = Size{Columns: 80, Rows: 12, CellWidthPixels: 9, CellHeightPixels: 18}

func TestGhosttyFrameAndKeyEncoding(t *testing.T) {
	model, err := newEmulator(testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer model.close()
	reply := model.write([]byte("\x1b[31m中\x1b[0m\x1b[6n"))
	frame := model.snapshot(testSize)
	if len(frame.Cells) < 2 || frame.Cells[0].Text != "中" || !frame.Cells[0].Wide || !frame.Cells[1].Continuation || frame.Cells[0].Foreground == 0 {
		t.Fatalf("colored wide cell was not rendered: %+v", frame.Cells[:min(2, len(frame.Cells))])
	}
	if string(reply) != "\x1b[1;3R" {
		t.Fatalf("cursor reply = %q", reply)
	}
	if got := string(model.key(Key{Name: "c", Ctrl: true})); got != "\x03" {
		t.Fatalf("Ctrl+C = %q", got)
	}
	if data, safe := model.paste("first\nsecond"); safe || len(data) != 0 {
		t.Fatal("an unbracketed multiline paste would submit a command")
	}
	model.write([]byte("\x1b[?1049h\x1b[H\x1b[?2004hALT"))
	if data, safe := model.paste("hello\nworld"); !safe || string(data) != "\x1b[200~hello\nworld\x1b[201~" {
		t.Fatalf("paste = %q", data)
	}
	if frame := model.snapshot(testSize); frame.Cells[0].Text != "A" {
		t.Fatalf("alternate screen = %+v", frame.Cells[0])
	}
}

// TestGhosttyCommandOutput checks that VT capture preserves ANSI styling and survives scrolling.
func TestGhosttyCommandOutput(t *testing.T) {
	model, err := newEmulator(testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer model.close()
	model.write([]byte("previous output\r\n> command\r\n"))
	model.beginCommand()
	model.write([]byte("\x1b[32mfirst output\x1b[0m\r\n" + strings.Repeat("middle\r\n", testSize.Rows) + "last output"))
	output := model.commandOutput()
	if !strings.Contains(output, "first output") || !strings.Contains(output, "last output") || !strings.Contains(output, "\x1b[") {
		t.Fatalf("VT command output = %q", output)
	}

	// Replaying the captured VT into a static session preserves color and alignment.
	replay, err := NewStatic(output, "completed", testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer replay.Close()
	frame := replay.Frame()
	if frame == nil || !strings.Contains(frame.FullText, "first output") || !strings.Contains(frame.FullText, "last output") {
		t.Fatalf("replay frame text = %+v", frame)
	}
}

// TestGhosttySearch verifies native Ghostty search, case sensitivity, and match navigation.
func TestGhosttySearch(t *testing.T) {
	replay, err := NewStatic("Alpha\nbeta\nalpha\nALPHA", "completed", testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer replay.Close()

	replay.Search("alpha", false)
	frame := replay.Frame()
	if frame.SearchTotal != 3 || frame.SearchIndex != 0 {
		t.Fatalf("case-insensitive search = total %d index %d", frame.SearchTotal, frame.SearchIndex)
	}
	replay.MoveSearch(1)
	if frame := replay.Frame(); frame.SearchIndex != 1 {
		t.Fatalf("next match index = %d, want 1", frame.SearchIndex)
	}
	replay.MoveSearch(-1)
	if frame := replay.Frame(); frame.SearchIndex != 0 {
		t.Fatalf("prev match index = %d, want 0", frame.SearchIndex)
	}

	replay.Search("alpha", true)
	if frame := replay.Frame(); frame.SearchTotal != 1 || frame.SearchIndex != 0 {
		t.Fatalf("case-sensitive search = total %d index %d, want 1/0", frame.SearchTotal, frame.SearchIndex)
	}

	replay.Search("", false)
	if frame := replay.Frame(); frame.SearchTotal != 0 || frame.SearchIndex != -1 {
		t.Fatalf("cleared search = total %d index %d", frame.SearchTotal, frame.SearchIndex)
	}
}

// TestGhosttyLiveFrameOmitsScrollbackText keeps per-frame snapshots cheap: the live frame carries
// the viewport text only, while Session.FullText returns the whole scrollback on demand.
func TestGhosttyLiveFrameOmitsScrollbackText(t *testing.T) {
	model, err := newEmulator(testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer model.close()
	var output strings.Builder
	for line := 0; line < testSize.Rows*3; line++ {
		output.WriteString("line-" + strconv.Itoa(line) + "\r\n")
	}
	model.write([]byte(output.String()))
	frame := model.snapshot(testSize)
	if strings.Contains(frame.FullText, "line-0\n") || !strings.Contains(frame.FullText, "line-"+strconv.Itoa(testSize.Rows*3-1)) {
		t.Fatalf("viewport text = %q", frame.FullText)
	}
	if full := model.screenText(false); !strings.Contains(full, "line-0\n") {
		t.Fatalf("scrollback text lost its first line: %q", full)
	}

	replay, err := NewStatic(output.String(), "completed", testSize)
	if err != nil {
		t.Fatal(err)
	}
	defer replay.Close()
	if text := replay.FullText(); !strings.Contains(text, "line-0\n") {
		t.Fatalf("static FullText = %q", text)
	}
}

// TestSingleCommandPTY verifies isolated single-command execution, exit code, and post-exit search.
func TestSingleCommandPTY(t *testing.T) {
	interpreter := "sh"
	command := "printf 'woxfind\\nwoxfind\\n'"
	if runtime.GOOS == "windows" {
		interpreter = "cmd"
		command = "echo woxfind & echo woxfind"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	exited := make(chan struct{})
	var gotCode int
	var gotPlain string
	session, err := StartCommand(ctx, Options{Interpreter: interpreter, Directory: t.TempDir(), Command: command}, testSize, CommandHooks{
		OnExit: func(exitCode int, _ bool, _ string, plainOutput string, _ error) {
			gotCode = exitCode
			gotPlain = plainOutput
			close(exited)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	select {
	case <-exited:
	case <-ctx.Done():
		t.Fatal("single command did not exit")
	}
	if gotCode != 0 || strings.Count(gotPlain, "woxfind") != 2 {
		t.Fatalf("exitCode=%d plain=%q", gotCode, gotPlain)
	}

	// Post-exit search must continue working while the session remains open.
	sub, unsub := session.Subscribe()
	defer unsub()
	session.Search("woxfind", false)
	for {
		if frame := session.Frame(); frame != nil && frame.SearchTotal == 2 {
			break
		}
		select {
		case <-sub:
		case <-ctx.Done():
			t.Fatalf("post-exit search did not update: %+v", session.Frame())
		}
	}
}

// TestInteractivePTY checks that the actual platform shell accepts commands and delivers its last screen.
func TestInteractivePTY(t *testing.T) {
	interpreter := "sh"
	command := "printf '%s%s\\n' WOX_SHELL_ READY; exit"
	if runtime.GOOS == "windows" {
		interpreter = "cmd"
		command = "echo WOX_SHELL_^READY & exit"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := StartInteractive(ctx, Options{Interpreter: interpreter, Directory: t.TempDir()}, testSize, InteractiveHooks{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	sub, unsub := session.Subscribe()
	defer unsub()
	if !session.Text(command) || !session.Key(Key{Name: "enter"}) {
		t.Fatal("shell did not accept input")
	}
	for {
		if frame := session.Frame(); frame != nil && frame.Exited {
			if frame.Err != nil || !strings.Contains(frame.FullText, "WOX_SHELL_READY") {
				t.Fatalf("shell output = %q, exit error = %v", frame.FullText, frame.Err)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("shell did not exit: %+v", session.Frame())
		case <-sub:
		}
	}
}

// TestInteractivePTYResizeAndClose exercises native resize and cancellation with a live shell.
func TestInteractivePTYResizeAndClose(t *testing.T) {
	interpreter := "sh"
	if runtime.GOOS == "windows" {
		interpreter = "cmd"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := StartInteractive(ctx, Options{Interpreter: interpreter, Directory: t.TempDir()}, testSize, InteractiveHooks{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	sub, unsub := session.Subscribe()
	defer unsub()
	size := Size{Columns: 51, Rows: 20, CellWidthPixels: 13, CellHeightPixels: 24}
	session.Resize(size)
	for session.Frame() == nil || session.Frame().Size != size {
		select {
		case <-ctx.Done():
			t.Fatal("shell resize timed out")
		case <-sub:
		}
	}
	session.Close()
	select {
	case <-session.Done():
	case <-ctx.Done():
		t.Fatal("shell teardown timed out")
	}
}

// TestInteractivePTYPythonREPL verifies that interactive mode launches python as a live REPL and executes code.
func TestInteractivePTYPythonREPL(t *testing.T) {
	interpreter := ""
	for _, candidate := range []string{"python3", "python"} {
		if _, err := exec.LookPath(candidate); err == nil {
			interpreter = candidate
			break
		}
	}
	if interpreter == "" {
		t.Skip("python interpreter not found in PATH")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := StartInteractive(ctx, Options{Interpreter: interpreter, Directory: t.TempDir()}, testSize, InteractiveHooks{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	sub, unsub := session.Subscribe()
	defer unsub()

	waitForText := func(needle string) {
		t.Helper()
		for {
			if frame := session.Frame(); frame != nil && strings.Contains(frame.FullText, needle) {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %q, frame = %+v", needle, session.Frame())
			case <-sub:
			}
		}
	}

	waitForText(">>>")
	if !session.Text(`print("WOX_" + "REPL_OK")`) || !session.Key(Key{Name: "enter"}) {
		t.Fatal("python REPL did not accept input")
	}
	waitForText("WOX_REPL_OK")

	if !session.Text("exit()") || !session.Key(Key{Name: "enter"}) {
		t.Fatal("python REPL did not accept exit()")
	}
	for {
		if frame := session.Frame(); frame != nil && frame.Exited {
			if frame.Err != nil {
				t.Fatalf("python REPL exit error = %v, output = %q", frame.Err, frame.FullText)
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("python REPL did not exit: %+v", session.Frame())
		case <-sub:
		}
	}
}

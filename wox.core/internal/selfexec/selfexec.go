// Package selfexec runs internal tasks in a fresh copy of the current executable.
// Because helpers re-exec the main binary before app startup, package init() functions across
// wox.core must remain lightweight and avoid file I/O, goroutines, or heavy native setup.
package selfexec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

const flag = "--internal-helper"

// Task identifies a private command. Feature packages own their task names.
type Task string

// Dispatch consumes the reserved flag even for malformed or unsupported tasks, so a
// broken helper invocation cannot accidentally start a second launcher or test suite.
func Dispatch(args []string, handlers map[Task]func() int) (code int, handled bool) {
	if len(args) == 0 || args[0] != flag {
		return 0, false
	}
	if len(args) == 2 {
		if run := handlers[Task(args[1])]; run != nil {
			return run(), true
		}
	}
	return 2, true
}

// Command leaves stdio and extra descriptors to the caller for interactive sessions.
func Command(ctx context.Context, task Task) (*exec.Cmd, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable for %s: %w", task, err)
	}
	cmd := exec.CommandContext(ctx, path, flag, string(task))
	configureCommand(cmd)
	return cmd, nil
}

// CallJSON sends one request, waits for exit and decodes the reply only on a clean exit.
func CallJSON(ctx context.Context, task Task, request, response any) error {
	cmd, err := Command(ctx, task)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("encode %s request: %w", task, err)
	}
	cmd.Stdin = bytes.NewReader(payload)
	output, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if detail := strings.TrimSpace(string(exitErr.Stderr)); detail != "" {
				return fmt.Errorf("run %s: %w (%s)", task, err, detail)
			}
		}
		return fmt.Errorf("run %s: %w", task, err)
	}
	if err := json.Unmarshal(output, response); err != nil {
		return fmt.Errorf("decode %s response: %w", task, err)
	}
	return nil
}

// ServeJSON keeps transport failures in the exit status and feature outcomes in the reply.
func ServeJSON[Request, Response any](in io.Reader, out io.Writer, handle func(Request) Response) int {
	var request Request
	if err := json.NewDecoder(in).Decode(&request); err != nil {
		return 1
	}
	if err := json.NewEncoder(out).Encode(handle(request)); err != nil {
		return 1
	}
	return 0
}

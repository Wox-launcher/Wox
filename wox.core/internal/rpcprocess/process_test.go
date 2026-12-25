package rpcprocess

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wox/internal/rpc"
	"wox/internal/selfexec"
	"wox/util"
)

const (
	first  selfexec.Task = "first"
	second selfexec.Task = "second"
)

// Re-exec this test binary to exercise stdin bootstrap, authentication and process exit.
func TestMain(m *testing.M) {
	if code, ok := selfexec.Dispatch(os.Args[1:], map[selfexec.Task]func() int{first: serveTest, second: serveTest}); ok {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func serveTest() int {
	var value int
	p, err := Connect(&value)
	if err != nil {
		return 2
	}
	rpc.Bind(p, "value", func(context.Context, bool) (any, error) { return value, nil })
	rpc.Bind(p, "exit", func(context.Context, bool) (any, error) { p.Close(); return nil, nil })
	_ = p.Serve()
	if value < 0 {
		return -value
	}
	return 0
}

// A wrong nonce must fail before method dispatch.
func TestRejectWrongSecret(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go b.Write(make([]byte, 32))
	if err := authenticate(a, [32]byte{1}); err == nil {
		t.Fatal("accepted wrong secret")
	}
}

// Concurrent opens share a process. Switching tasks drains the previous subscription before rebinding.
func TestSessionLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var manager Manager
	var starts, ends atomic.Int32
	var busy atomic.Bool
	busy.Store(true)
	spec := Spec{Task: first, Init: 42, Disconnected: func() { ends.Add(1) }, Retire: func(ctx context.Context, p *rpc.Peer) error {
		if busy.Load() {
			return errors.New("busy")
		}
		return p.Notify(ctx, "exit", true)
	}}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			p, created, err := manager.Open(ctx, spec)
			if err != nil {
				t.Error(err)
				return
			}
			if created {
				starts.Add(1)
			}
			var value int
			if err := p.Call(ctx, "value", true, &value); err != nil || value != 42 {
				t.Errorf("bootstrap %d: %v", value, err)
			}
		})
	}
	wg.Wait()
	if starts.Load() != 1 {
		t.Fatalf("launched %d children", starts.Load())
	}
	spec.Task = second
	spec.Init = 7
	if _, _, err := manager.Open(ctx, spec); err == nil {
		t.Fatal("replaced busy session")
	}
	if task, _ := manager.Current(); task != first {
		t.Fatal("lost busy session")
	}
	busy.Store(false)
	p, created, err := manager.Open(ctx, spec)
	if err != nil || !created || ends.Load() != 1 {
		t.Fatalf("switch: %v %v %d", err, created, ends.Load())
	}
	if err := p.Notify(ctx, "exit", true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Done():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	p, created, err = manager.Open(ctx, spec)
	if err != nil || !created || ends.Load() != 2 {
		t.Fatalf("restart: %v %v %d", err, created, ends.Load())
	}
	var v int
	if err := p.Call(ctx, "value", true, &v); err != nil || v != 7 {
		t.Fatalf("restart payload: %d %v", v, err)
	}
	cancel()
	select {
	case <-p.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("helper survived parent cancellation")
	}
	waitCtx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	if err := manager.WaitForExit(waitCtx, p); err != nil || ends.Load() != 3 {
		t.Fatalf("cleanup after cancellation: %v, disconnects %d", err, ends.Load())
	}
}

// A detached helper can finish its work without claiming or clearing the next interactive session.
func TestDetachedHelperReapedAfterReplacement(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	var manager Manager
	var disconnected atomic.Bool
	old, _, err := manager.Open(ctx, Spec{Task: first, Init: 1, Disconnected: func() { disconnected.Store(true) }})
	if err != nil {
		t.Fatal(err)
	}
	child := manager.active.Load()
	if !manager.Detach(old) {
		t.Fatal("could not release current helper")
	}
	if _, p := manager.Current(); p != nil {
		t.Fatal("detached helper still receives interactive events")
	}
	next, started, err := manager.Open(ctx, Spec{Task: first, Init: 2})
	if err != nil || !started || manager.Detach(old) {
		t.Fatalf("replacement session: started=%v err=%v", started, err)
	}
	defer next.Close()
	var value int
	if err := old.Call(ctx, "value", true, &value); err != nil || value != 1 {
		t.Fatalf("detached session: value=%d err=%v", value, err)
	}
	if err := child.Close(); err != nil || !disconnected.Load() {
		t.Fatalf("detached helper cleanup: %v", err)
	}
	if _, current := manager.Current(); current != next {
		t.Fatal("detached process cleared its replacement")
	}
}

// An independent archive must not block a second task or lose its connection when that task exits.
func TestIndependentProcesses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	archive, err := Start(ctx, Spec{Task: first, Init: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	editor, err := Start(ctx, Spec{Task: first, Init: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := editor.Close(); err != nil {
		t.Fatal(err)
	}
	var result int
	if err := archive.Peer.Call(ctx, "value", true, &result); err != nil || result != 1 {
		t.Fatalf("archive response %d: %v", result, err)
	}
	if err := archive.Peer.Notify(ctx, "exit", true); err != nil {
		t.Fatal(err)
	}
	if err := archive.Wait(); err != nil {
		t.Fatal(err)
	}
}

// A received result cannot hide a subsequent native teardown failure.
func TestProcessReportsFailedExitAfterReply(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, dir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dir, "user"))
	if err := util.GetLocation().Init(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child, err := Start(ctx, Spec{Task: first, Init: -7})
	if err != nil {
		t.Fatal(err)
	}
	var reply int
	if err := child.Peer.Call(ctx, "value", true, &reply); err != nil || reply != -7 {
		t.Fatalf("reply %d: %v", reply, err)
	}
	var exitErr *exec.ExitError
	if err := child.Close(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
		t.Fatalf("exit error = %v", err)
	}
}

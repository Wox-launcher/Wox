//go:build darwin || linux

package host

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestGroupFixture publishes real child PIDs, then stays alive until its group is stopped.
func TestGroupFixture(t *testing.T) {
	path := os.Getenv("WOX_TEST_GROUP_PIDS")
	if path == "" {
		return
	}
	helper := exec.Command("sleep", "40")
	detached := exec.Command("sleep", "40")
	detached.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	if err := detached.Start(); err != nil {
		_ = helper.Process.Kill()
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", helper.Process.Pid, detached.Process.Pid)), 0600); err != nil {
		t.Fatal(err)
	}
	_ = helper.Wait()
	_ = detached.Wait()
}

// TestHostGroupCleanup checks ownership and actual termination for both graceful stop and a host crash.
func TestHostGroupCleanup(t *testing.T) {
	for _, mode := range []string{"stop", "crash"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pids")
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(exe, "-test.run=^TestGroupFixture$")
			cmd.Env = append(os.Environ(), "WOX_TEST_GROUP_PIDS="+path)
			group, err := startHostGroup(cmd)
			if err != nil {
				t.Fatal(err)
			}
			_, cancel := context.WithCancelCause(context.Background())
			process := watchHostProcess(cmd, &hostStderr{}, group, cancel)
			defer process.stop()
			var helper, detached int
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				data, _ := os.ReadFile(path)
				if n, _ := fmt.Sscan(string(data), &helper, &detached); n == 2 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if detached == 0 {
				t.Fatal("fixture failed to start both children")
			}
			defer syscall.Kill(detached, syscall.SIGKILL)
			members, err := group.members()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, m := range members {
				if m.ProcessID == detached {
					t.Fatal("attributed detached child")
				}
				if m.ProcessID == helper {
					found = true
				}
			}
			if !found {
				t.Fatalf("helper %d missing from process group %v", helper, members)
			}
			if mode == "crash" {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			} else {
				process.stop()
			}
			select {
			case <-process.done:
			case <-time.After(5 * time.Second):
				t.Fatal("host did not exit")
			}
			deadline = time.Now().Add(3 * time.Second)
			for {
				// A killed orphan can remain a zombie until init reaps it.
				out, _ := exec.Command("ps", "-o", "stat=", "-p", fmt.Sprint(helper)).Output()
				if len(strings.TrimSpace(string(out))) == 0 || strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("helper still running: %s", out)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := syscall.Kill(detached, 0); err != nil {
				t.Fatalf("detached application was terminated: %v", err)
			}
		})
	}
}

package shell

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestOpenAsAdministratorRejectsInvalidPath(t *testing.T) {
	err := OpenAsAdministrator("invalid\x00path.exe")
	if err == nil {
		t.Fatal("expected invalid path to fail")
	}
	if !strings.Contains(err.Error(), "encode ShellExecute path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestOpenWithOwnerRejectsInvalidPath(t *testing.T) {
	err := OpenWithOwner("invalid\x00path", 0x1234)
	if err == nil || !strings.Contains(err.Error(), "encode ShellExecute path") {
		t.Fatalf("invalid owner-aware launch error = %v", err)
	}
}

func TestRunElevatedRejectsInvalidPath(t *testing.T) {
	_, err := RunElevated("invalid\x00path.exe", "-Command echo", "")
	if err == nil {
		t.Fatal("expected invalid path to fail")
	}
	if !strings.Contains(err.Error(), "encode ShellExecute path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunElevatedRejectsInvalidParameters(t *testing.T) {
	_, err := RunElevated("powershell.exe", "invalid\x00args", "")
	if err == nil {
		t.Fatal("expected invalid parameters to fail")
	}
	if !strings.Contains(err.Error(), "encode ShellExecute parameters") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestShellExecuteMaskUsesContextMenuForNamespaceObjects(t *testing.T) {
	mask := shellExecuteMask(`shell:AppsFolder\Example.App_123!App`)
	if mask&seeMaskInvokeIDList == 0 {
		t.Fatal("expected Shell namespace object to use SEE_MASK_INVOKEIDLIST")
	}

	fileMask := shellExecuteMask(`C:\Apps\Editor.exe`)
	if fileMask&seeMaskInvokeIDList != 0 {
		t.Fatal("expected filesystem path to preserve direct Shell execution")
	}

	panelMask := shellExecuteMask(`::{26EE0668-A00A-44D7-9371-BEB064C98683}\0\{F82DF8F7-8B9F-442E-A48C-818EA735FF9B}`)
	if panelMask&seeMaskInvokeIDList == 0 {
		t.Fatal("expected Control Panel parsing name to use SEE_MASK_INVOKEIDLIST")
	}
}

func TestCreateShellItemIDListHandlesSpecialPathCharacters(t *testing.T) {
	rootPath := t.TempDir()
	filePath := filepath.Join(rootPath, `$(Start-Process calc)& space dir`, `file $(Start-Process calc)& name.txt`)
	mustMkdirAll(t, filepath.Dir(filePath))
	mustWriteTestFile(t, filePath)

	itemIDList, err := createShellItemIDList(filePath)
	if err != nil {
		t.Fatalf("create Shell item ID list: %v", err)
	}
	if itemIDList == 0 {
		t.Fatal("expected non-zero Shell item ID list")
	}
	procILFree.Call(itemIDList)
}

func TestHideWindowCmdSetsCreateNoWindowAndPreservesExistingFlags(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "echo", "ok")
	HideWindowCmd(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be initialized")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("expected HideWindow to be true")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag, got %#x", cmd.SysProcAttr.CreationFlags)
	}

	withExisting := exec.Command("cmd.exe", "/c", "echo", "ok")
	withExisting.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	HideWindowCmd(withExisting)
	if withExisting.SysProcAttr.CreationFlags&windows.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("expected existing CREATE_NEW_PROCESS_GROUP flag to be preserved, got %#x", withExisting.SysProcAttr.CreationFlags)
	}
	if withExisting.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW flag to be added, got %#x", withExisting.SysProcAttr.CreationFlags)
	}

	PrepareLifetimeBoundCmd(withExisting)
	if withExisting.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("expected CREATE_NO_WINDOW to remain after PrepareLifetimeBoundCmd, got %#x", withExisting.SysProcAttr.CreationFlags)
	}
	if withExisting.SysProcAttr.CreationFlags&processJobCreateSuspended == 0 {
		t.Fatalf("expected CREATE_SUSPENDED flag from PrepareLifetimeBoundCmd, got %#x", withExisting.SysProcAttr.CreationFlags)
	}
}

func mustMkdirAll(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", path, err)
	}
}

func mustWriteTestFile(t *testing.T, path string) {
	t.Helper()

	if err := os.WriteFile(path, []byte("wox shell test"), 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
}

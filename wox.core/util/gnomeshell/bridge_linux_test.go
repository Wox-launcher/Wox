package gnomeshell

import (
	"os"
	"path/filepath"
	"testing"
)

// Missing session variables must never resolve the bridge in the working directory.
func TestSocketPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("WAYLAND_DISPLAY", "")
	if socketPath() != "" || Present() {
		t.Fatal("found a peer without a display")
	}
	t.Setenv("WAYLAND_DISPLAY", filepath.Join(dir, "wayland-2"))
	path := filepath.Join(dir, "wox-gnome-wayland-2.sock")
	if socketPath() != path {
		t.Fatal(socketPath())
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if Present() {
		t.Fatal("accepted a regular file as a peer")
	}
	t.Setenv("XDG_RUNTIME_DIR", "relative")
	if socketPath() != "" {
		t.Fatal("relative runtime directory accepted")
	}
}

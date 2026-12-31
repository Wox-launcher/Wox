// Package gnomeshell talks to the optional Wox extension over a per-display
// peer connection. It never publishes selection data on the session bus.
package gnomeshell

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	iface    = "io.github.WoxLauncher.Shell1"
	object   = dbus.ObjectPath("/io/github/WoxLauncher/Shell")
	timeout  = 150 * time.Millisecond
	MaxBytes = 32 << 20
)

var peer struct {
	sync.Mutex
	conn *dbus.Conn
}

// A desktop such as Ubuntu can advertise Unity even while running GNOME Shell.
func Present() bool {
	path := socketPath()
	info, err := os.Stat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func socketPath() string {
	dir, display := os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("WAYLAND_DISPLAY")
	if !filepath.IsAbs(dir) || display == "" {
		return ""
	}
	return filepath.Join(dir, "wox-gnome-"+filepath.Base(display)+".sock")
}

// Bound authentication too. A stale socket must not block a hotkey or the UI.
func connection(ctx context.Context) (*dbus.Conn, error) {
	peer.Lock()
	defer peer.Unlock()
	if peer.conn != nil && peer.conn.Connected() {
		return peer.conn, nil
	}
	path := socketPath()
	if path == "" {
		return nil, os.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	socket, err := new(net.Dialer).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	socket.SetDeadline(deadline)
	conn, err := dbus.NewConn(socket)
	if err != nil {
		socket.Close()
		return nil, err
	}
	if err = conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}); err != nil {
		conn.Close()
		return nil, err
	}
	socket.SetDeadline(time.Time{})
	listenForWidgetMoves(conn)
	peer.conn = conn
	return conn, nil
}

func call(ctx context.Context, method string, limit time.Duration, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	conn, err := connection(ctx)
	if err != nil {
		return &dbus.Call{Err: err}
	}
	return conn.Object(iface, object).CallWithContext(ctx, iface+"."+method, 0, args...)
}

// Monitor returns logical stage coordinates, including signed monitor origins.
func Monitor(active bool) (x, y, w, h int32, err error) {
	err = call(context.Background(), "Monitor", timeout, active).Store(&x, &y, &w, &h)
	return
}

func Place(x, y int32) error {
	return call(context.Background(), "Place", timeout, x, y).Err
}

func Origin() (x, y int32, err error) {
	err = call(context.Background(), "Origin", timeout).Store(&x, &y)
	return
}

type Window struct {
	PID                     int32
	ID, AppID, Class, Title string
	Fullscreen              bool
}

func Foreground(ctx context.Context) (w Window, err error) {
	err = call(ctx, "Foreground", timeout).Store(&w.PID, &w.ID, &w.AppID, &w.Class, &w.Title, &w.Fullscreen)
	return
}

// Offer is metadata only. Bind the transfer to this revision to avoid reading
// the next owner's bytes after checking the previous owner's sensitivity marker.
func Offer() (serial uint32, formats []string, err error) {
	err = call(context.Background(), "Offer", timeout).Store(&serial, &formats)
	return
}

func Read(serial uint32, mime string) (data []byte, err error) {
	err = call(context.Background(), "Read", 4*time.Second, serial, mime).Store(&data)
	return
}

func Write(mime string, data []byte) error {
	if len(data) > MaxBytes {
		return errors.New("clipboard exceeds GNOME extension transfer limit (32 MiB)")
	}
	return call(context.Background(), "Write", 4*time.Second, mime, data).Err
}

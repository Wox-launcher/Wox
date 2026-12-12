//go:build darwin || linux

// Package localipc connects Wox processes within a single user's data directory.
package localipc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// directory uses a short path even when the Wox data directory exceeds sun_path.
func directory(dataDir string) (string, error) {
	hash := sha256.Sum256([]byte(filepath.Clean(dataDir)))
	dir := fmt.Sprintf("/tmp/wox-%d-%x", os.Getuid(), hash[:12])
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return "", fmt.Errorf("unsafe Wox IPC directory: %s", dir)
	}
	return dir, nil
}

type listener struct {
	*net.UnixListener
	lock *os.File
}

func (l *listener) Close() error {
	err := l.UnixListener.Close()
	_ = l.lock.Close()
	return err
}

// Listen holds an advisory lock until the socket has been closed and unlinked.
// Thus crash recovery cannot remove a socket just bound by another process.
func Listen(dataDir, service string) (net.Listener, error) {
	return listen(dataDir, service, true)
}

func listen(dataDir, service string, shared bool) (net.Listener, error) {
	dir, err := directory(dataDir)
	if err != nil {
		return nil, err
	}
	addr := filepath.Join(dir, service)
	if !shared {
		return privateSocket(addr)
	}
	lock, err := os.OpenFile(addr+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	if err = os.Remove(addr); err != nil && !errors.Is(err, os.ErrNotExist) {
		lock.Close()
		return nil, err
	}
	socket, err := privateSocket(addr)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &listener{UnixListener: socket, lock: lock}, nil
}

func Dial(dataDir, service string) (net.Conn, error) {
	dir, err := directory(dataDir)
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", filepath.Join(dir, service), 2*time.Second)
}

func DialAddress(ctx context.Context, address string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", address)
}

// The enclosing directory protects the socket even before chmod takes effect.
func privateSocket(addr string) (*net.UnixListener, error) {
	socket, err := net.ListenUnix("unix", &net.UnixAddr{Name: addr, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(addr, 0600); err != nil {
		socket.Close()
		return nil, err
	}
	return socket, nil
}

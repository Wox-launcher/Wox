// Package rpcprocess runs selfexec helpers with a private duplex RPC stream.
package rpcprocess

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"wox/internal/localipc"
	"wox/internal/rpc"
	"wox/internal/selfexec"
	"wox/util"
)

// Spec supplies application behavior without coupling the process manager to UI or plugin types.
// Bind runs once before Serve. Retire requests graceful shutdown when switching tasks.
type Spec struct {
	Task         selfexec.Task
	Init         any
	Bind         func(*rpc.Peer)
	Retire       func(context.Context, *rpc.Peer) error
	Disconnected func()
}

// Process owns one authenticated child until both its stream and OS process have exited.
type Process struct {
	task     selfexec.Task
	Peer     *rpc.Peer
	retire   func(context.Context, *rpc.Peer) error
	released chan struct{}
	exitErr  error
}

// Manager serializes launches while event producers can look up the active peer without blocking.
type Manager struct {
	launch sync.Mutex
	active atomic.Pointer[Process]
}

func (m *Manager) Current() (selfexec.Task, *rpc.Peer) {
	if s := m.active.Load(); s != nil {
		return s.task, s.Peer
	}
	return "", nil
}

// Detach lets a helper finish independently after it has relinquished its interactive session.
// The original lifetime, disconnect callback and process reaper still apply.
func (m *Manager) Detach(peer *rpc.Peer) bool {
	s := m.active.Load()
	return s != nil && s.Peer == peer && m.active.CompareAndSwap(s, nil)
}

// WaitForExit waits for a particular helper to release its native resources and finish cleanup.
// A closed RPC stream alone does not mean the OS has finished transferring window focus.
func (m *Manager) WaitForExit(ctx context.Context, peer *rpc.Peer) error {
	s := m.active.Load()
	if s == nil || s.Peer != peer {
		return nil
	}
	select {
	case <-s.released:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Open reuses the current peer or waits for the previous task's cleanup before binding a new one.
// The lifetime controls the process. The shorter switch deadline never kills a busy helper.
func (m *Manager) Open(lifetime context.Context, spec Spec) (*rpc.Peer, bool, error) {
	m.launch.Lock()
	defer m.launch.Unlock()
	if old := m.active.Load(); old != nil {
		ctx, cancel := context.WithTimeout(lifetime, 10*time.Second)
		defer cancel()
		select {
		case <-old.Peer.Done():
		default:
			if old.task == spec.Task {
				return old.Peer, false, nil
			}
			if old.retire == nil {
				return nil, false, errors.New("helper does not support replacement")
			}
			if err := old.retire(ctx, old.Peer); err != nil && !errors.Is(err, io.ErrClosedPipe) {
				return nil, false, err
			}
		}
		if err := m.WaitForExit(ctx, old.Peer); err != nil {
			return nil, false, err
		}
	}
	child, err := start(lifetime, spec, m)
	if err != nil {
		return nil, false, err
	}
	return child.Peer, true, nil
}

// Start creates an independent session. Its owner decides when to reuse or close it.
func Start(lifetime context.Context, spec Spec) (*Process, error) {
	return start(lifetime, spec, nil)
}

// Wait includes process exit so callers can safely consume committed files and delete staging files.
func (child *Process) Wait() error {
	<-child.released
	return child.exitErr
}

// Close lets the helper finish native cleanup before the disconnect watchdog intervenes.
func (child *Process) Close() error {
	child.Peer.Close()
	return child.Wait()
}

// Publish a managed session before serving its first callback.
func start(lifetime context.Context, spec Spec, owner *Manager) (*Process, error) {
	ctx, cancel := context.WithCancel(lifetime)
	exited := make(chan error, 1)
	conn, err := launch(ctx, spec.Task, spec.Init, exited)
	if err != nil {
		cancel()
		return nil, err
	}
	p := rpc.New(conn)
	if spec.Bind != nil {
		spec.Bind(p)
	}
	child := &Process{task: spec.Task, Peer: p, retire: spec.Retire, released: make(chan struct{})}
	if owner != nil {
		owner.active.Store(child)
	}
	util.Go(ctx, "serve "+string(spec.Task)+" helper", func() {
		defer close(child.released)
		defer cancel()
		if owner != nil {
			defer owner.active.CompareAndSwap(child, nil)
		}
		_ = p.Serve()
		// The native event loop can still be unwinding after the child closes the stream.
		timeout := time.AfterFunc(3*time.Second, cancel)
		defer timeout.Stop()
		if spec.Disconnected != nil {
			spec.Disconnected()
		}
		child.exitErr = <-exited
	})
	return child, nil
}

type bootstrap struct {
	Address, Level string
	Secret         [32]byte
	Init           json.RawMessage
}

// launch hands the private endpoint and a one-use nonce to the intended child through stdin.
func launch(ctx context.Context, task selfexec.Task, init any, exited chan<- error) (net.Conn, error) {
	data, err := json.Marshal(init)
	if err != nil {
		return nil, err
	}
	listener, err := localipc.ListenPrivate(util.GetLocation().GetWoxDataDirectory())
	if err != nil {
		return nil, err
	}
	defer listener.Close()
	boot := bootstrap{Address: listener.Addr().String(), Init: data}
	if _, err = rand.Read(boot.Secret[:]); err != nil {
		return nil, err
	}
	cmd, err := selfexec.Command(ctx, task)
	if err != nil {
		return nil, err
	}
	cmd.Stderr, boot.Level = util.GetLogger().ChildLogOutput()
	data, err = json.Marshal(boot)
	if err != nil {
		return nil, err
	}
	cmd.Stdin = bytes.NewReader(data)
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		err := cmd.Wait()
		if err != nil && ctx.Err() == nil {
			util.GetLogger().Warn(ctx, fmt.Sprintf("%s helper exited: %v", task, err))
		}
		_ = listener.Close()
		exited <- err
	}()
	timer := time.AfterFunc(8*time.Second, func() { _ = listener.Close() })
	defer timer.Stop()
	conn, err := listener.Accept()
	if err != nil {
		return nil, err
	}
	if err := authenticate(conn, boot.Secret); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// authenticate completes before any RPC handlers are exposed on the stream.
func authenticate(conn net.Conn, expected [32]byte) error {
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}
	var secret [32]byte
	if _, err := io.ReadFull(conn, secret[:]); err != nil || subtle.ConstantTimeCompare(secret[:], expected[:]) != 1 {
		return errors.New("helper handshake failed")
	}
	return conn.SetReadDeadline(time.Time{})
}

// Connect restores the caller's launch payload and logger. Bind handlers before starting Serve.
func Connect(init any) (*rpc.Peer, error) {
	var boot bootstrap
	if err := json.NewDecoder(os.Stdin).Decode(&boot); err != nil {
		return nil, err
	}
	util.InitChildLogger(os.Stderr, boot.Level)
	if err := json.Unmarshal(boot.Init, init); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := localipc.DialAddress(ctx, boot.Address)
	if err != nil {
		return nil, err
	}
	if _, err = conn.Write(boot.Secret[:]); err != nil {
		conn.Close()
		return nil, err
	}
	return rpc.New(conn), nil
}

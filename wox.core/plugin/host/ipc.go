package host

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"
	"wox/util"
)

const maxHostFrame = 64 << 20

// A dedicated stream keeps plugin stdout and stderr independent of RPC framing.
type ipcClient struct {
	conn   net.Conn
	done   chan struct{}
	writer chan struct{}
	once   sync.Once
}

// Accept exactly one child. Startup cancellation must interrupt both Accept and
// a partially received handshake, without shortening the established session.
func (w *IPCHost) acceptHost(ctx context.Context, listener net.Listener, secret string) error {
	startup, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	stop := context.AfterFunc(startup, func() { listener.Close() })
	conn, err := listener.Accept()
	stop()
	if err != nil {
		if startup.Err() != nil {
			return context.Cause(startup)
		}
		return err
	}
	stop = context.AfterFunc(startup, func() { conn.Close() })
	proof, err := readFrame(conn, len(secret))
	if !stop() || startup.Err() != nil {
		conn.Close()
		return context.Cause(startup)
	}
	if err != nil || subtle.ConstantTimeCompare(proof, []byte(secret)) != 1 {
		conn.Close()
		return errors.New("invalid host handshake")
	}
	w.attachHost(ctx, conn)
	return nil
}

// Read in order and dispatch independently so a callback may issue a nested RPC.
func (w *IPCHost) attachHost(ctx context.Context, conn net.Conn) {
	client := &ipcClient{conn: conn, done: make(chan struct{}), writer: make(chan struct{}, 1)}
	w.statusLock.Lock()
	w.connection = client
	w.statusLock.Unlock()
	util.Go(ctx, "script host reader", func() {
		defer client.Close(ctx)
		for {
			frame, err := readFrame(conn, maxHostFrame)
			if err != nil {
				return
			}
			util.Go(ctx, "script host message", func() { w.onMessage(string(frame)) })
		}
	})
}

// Check the advertised size before allocating the RPC payload.
func readFrame(r io.Reader, limit int) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint32(header[:])
	if size == 0 || size > uint32(limit) {
		return nil, errors.New("invalid host frame length")
	}
	data := make([]byte, size)
	_, err := io.ReadFull(r, data)
	return data, err
}

func (c *ipcClient) Close(context.Context) { c.once.Do(func() { close(c.done); c.conn.Close() }) }
func (c *ipcClient) IsConnected() bool {
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}

func (c *ipcClient) Send(ctx context.Context, data []byte) error {
	_, err := c.SendWithLifetime(ctx, data)
	return err
}

// Serialize whole frames. A failed write may leave a partial frame and must
// close the connection so no subsequent response can be misinterpreted.
func (c *ipcClient) SendWithLifetime(ctx context.Context, data []byte) (<-chan struct{}, error) {
	if len(data) == 0 || len(data) > maxHostFrame {
		return nil, errors.New("invalid host frame length")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		return nil, net.ErrClosed
	case c.writer <- struct{}{}:
	}
	defer func() { <-c.writer }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(15 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.conn.SetWriteDeadline(deadline); err != nil {
		return nil, err
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(data)))
	frames := net.Buffers{header[:], data}
	if _, err := frames.WriteTo(c.conn); err != nil {
		c.Close(ctx)
		return nil, err
	}
	return c.done, nil
}

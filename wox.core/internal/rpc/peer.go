// Package rpc multiplexes calls and notifications in both directions on one private stream.
package rpc

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"wox/util"
)

type Handler func(context.Context, json.RawMessage) (any, error)
type kind uint8

const (
	request kind = iota + 1
	response
	notification
	cancellation
)
const maxFrame = 128 << 20

type message struct {
	Kind    kind
	ID      uint64
	Method  string          `json:",omitempty"`
	Payload json.RawMessage `json:",omitempty"`
	Error   string          `json:",omitempty"`
}

// Peer owns its stream. Each direction has an independent request ID space.
// Register handlers before starting Serve. Handlers may call back into the peer.
type Peer struct {
	stream   io.ReadWriteCloser
	ctx      context.Context
	cancel   context.CancelFunc
	once     sync.Once
	next     atomic.Uint64
	handlers *util.HashMap[string, Handler]
	pending  *util.HashMap[uint64, chan message]
	running  *util.HashMap[uint64, context.CancelFunc]
	outgoing chan []byte
}

// New prepares a bidirectional endpoint. Start Serve once after binding methods.
func New(stream io.ReadWriteCloser) *Peer {
	ctx, cancel := context.WithCancel(context.Background())
	return &Peer{
		stream: stream, ctx: ctx, cancel: cancel,
		handlers: util.NewHashMap[string, Handler](),
		pending:  util.NewHashMap[uint64, chan message](),
		running:  util.NewHashMap[uint64, context.CancelFunc](),
		outgoing: make(chan []byte, 16),
	}
}
func (p *Peer) Done() <-chan struct{}           { return p.ctx.Done() }
func (p *Peer) Close()                          { p.once.Do(func() { p.cancel(); _ = p.stream.Close() }) }
func (p *Peer) Handle(method string, h Handler) { p.handlers.Store(method, h) }

// Bind checks the request type before invoking a handler.
func Bind[T any](p *Peer, method string, fn func(context.Context, T) (any, error)) {
	p.Handle(method, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var v T
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return fn(ctx, v)
	})
}

// send queues a complete immutable frame. One writer keeps concurrent calls from interleaving.
func (p *Peer) send(ctx context.Context, m message, value any) error {
	if p.ctx.Err() != nil {
		return io.ErrClosedPipe
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if value != nil || m.Kind == request || m.Kind == notification {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		m.Payload = data
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(b) > maxFrame {
		return errors.New("rpc frame too large")
	}
	select {
	case <-p.Done():
		return io.ErrClosedPipe
	case <-ctx.Done():
		return ctx.Err()
	case p.outgoing <- b:
		return nil
	}
}

// Notify queues an event without waiting for delivery or handler completion.
func (p *Peer) Notify(ctx context.Context, method string, in any) error {
	return p.send(ctx, message{Kind: notification, Method: method}, in)
}

// Call waits for its own reply, even when handlers finish out of order.
func (p *Peer) Call(ctx context.Context, method string, in, out any) error {
	id := p.next.Add(1)
	reply := make(chan message, 1)
	p.pending.Store(id, reply)
	defer p.pending.Delete(id)
	if err := p.send(ctx, message{Kind: request, ID: id, Method: method}, in); err != nil {
		return err
	}
	select {
	case <-p.Done():
		return io.ErrClosedPipe
	case <-ctx.Done():
		// A stalled writer must not extend the caller's deadline.
		go p.send(p.ctx, message{Kind: cancellation, ID: id}, nil)
		return ctx.Err()
	case m := <-reply:
		if m.Error != "" {
			return errors.New(m.Error)
		}
		if out != nil && len(m.Payload) > 0 {
			return json.Unmarshal(m.Payload, out)
		}
		return nil
	}
}

// writeLoop closes both directions on a partial write. The next frame cannot be recovered.
func (p *Peer) writeLoop() {
	defer p.Close()
	var size [4]byte
	for {
		select {
		case <-p.Done():
			return
		case b := <-p.outgoing:
			binary.BigEndian.PutUint32(size[:], uint32(len(b)))
			if n, err := p.stream.Write(size[:]); err != nil || n != 4 {
				return
			}
			if n, err := p.stream.Write(b); err != nil || n != len(b) {
				return
			}
		}
	}
}

// Serve keeps reading while handlers run so nested calls cannot deadlock the reader.
func (p *Peer) Serve() error {
	defer p.Close()
	go p.writeLoop()
	var size [4]byte
	for {
		if _, err := io.ReadFull(p.stream, size[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(size[:])
		if n == 0 || n > maxFrame {
			return errors.New("invalid rpc frame length")
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(p.stream, data); err != nil {
			return err
		}
		var m message
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
		switch m.Kind {
		case response:
			if ch, ok := p.pending.LoadAndDelete(m.ID); ok {
				ch <- m
			}
		case cancellation:
			if cancel, ok := p.running.Load(m.ID); ok {
				cancel()
			}
		case request, notification:
			ctx, cancel := context.WithCancel(p.ctx)
			if m.Kind == request {
				p.running.Store(m.ID, cancel)
			}
			go p.dispatch(ctx, cancel, m)
		default:
			return errors.New("invalid rpc message kind")
		}
	}
}

// dispatch confines a failing handler to its request and always releases its cancellation state.
func (p *Peer) dispatch(ctx context.Context, cancel context.CancelFunc, m message) {
	defer cancel()
	var result any
	var err error
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("rpc handler %s panicked", m.Method)
			util.GetLogger().Error(ctx, err.Error())
		}
		if m.Kind != request {
			return
		}
		p.running.Delete(m.ID)
		if ctx.Err() != nil {
			return
		}
		reply := message{Kind: response, ID: m.ID}
		if err == nil {
			err = p.send(ctx, reply, result)
		}
		if err != nil {
			reply.Error = err.Error()
			_ = p.send(ctx, reply, nil)
		}
	}()
	h, ok := p.handlers.Load(m.Method)
	if !ok {
		err = fmt.Errorf("unknown rpc method %q", m.Method)
		return
	}
	result, err = h(ctx, m.Payload)
}

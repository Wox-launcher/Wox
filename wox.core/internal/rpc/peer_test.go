package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

// A reverse call from a handler must not block unrelated calls or cancellation.
func TestDuplex(t *testing.T) {
	x, y := net.Pipe()
	a, b := New(x), New(y)
	defer a.Close()
	defer b.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	Bind(a, "double", func(_ context.Context, n int) (any, error) { return 2 * n, nil })
	Bind(b, "reverse", func(ctx context.Context, n int) (any, error) {
		var out int
		err := b.Call(ctx, "double", n, &out)
		return out, err
	})
	started, stopped, notified := make(chan struct{}), make(chan struct{}), make(chan struct{})
	b.Handle("block", func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	})
	b.Handle("event", func(context.Context, json.RawMessage) (any, error) { close(notified); return nil, nil })
	go a.Serve()
	go b.Serve()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			var out int
			if err := a.Call(ctx, "reverse", i, &out); err != nil || out != 2*i {
				t.Errorf("call %d: %d %v", i, out, err)
			}
		})
	}
	wg.Wait()
	if err := a.Call(ctx, "absent", nil, nil); err == nil {
		t.Fatal("missing handler")
	}
	if err := a.Notify(ctx, "event", nil); err != nil {
		t.Fatal(err)
	}
	sub, stop := context.WithCancel(ctx)
	wg.Go(func() {
		if err := a.Call(sub, "block", nil, nil); !errors.Is(err, context.Canceled) {
			t.Errorf("cancel %v", err)
		}
	})
	for _, ch := range []chan struct{}{started, notified} {
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	stop()
	wg.Wait()
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	b.Close()
	if err := a.Call(ctx, "reverse", 1, nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

// Disconnect releases both ends of a call, even with no caller deadline.
func TestDisconnect(t *testing.T) {
	x, y := net.Pipe()
	a, b := New(x), New(y)
	defer a.Close()
	defer b.Close()
	started, stopped := make(chan struct{}), make(chan struct{})
	Bind(b, "block", func(ctx context.Context, _ any) (any, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	})
	go a.Serve()
	go b.Serve()
	result := make(chan error, 1)
	go func() { result <- a.Call(t.Context(), "block", nil, nil) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("call did not start")
	}
	a.Close()
	if err := a.Notify(t.Context(), "closed", nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("notify after close: %v", err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("caller still blocked")
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("handler still blocked")
	}
}

// A partial completion must never be dispatched as a valid screenshot or OCR response.
func TestRejectTruncatedFrame(t *testing.T) {
	left, right := net.Pipe()
	peer := New(left)
	defer peer.Close()
	go func() {
		defer right.Close()
		_, _ = right.Write([]byte{0, 0, 0, 8, '{', '}'})
	}()
	if err := peer.Serve(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated frame: %v", err)
	}
}

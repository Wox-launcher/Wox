package util

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"
	"wox/network"

	"github.com/gorilla/websocket"
)

// ErrWebsocketHandshake identifies a connected server with an incompatible handshake.
var ErrWebsocketHandshake = errors.New("websocket handshake validation failed")

type WebsocketClient struct {
	url                  string
	headers              http.Header
	expectedHeaders      http.Header
	conn                 *websocket.Conn
	cancelReceiveMsgChan chan struct{}
	onReceiveMsg         func(data []byte)
	reconnectCount       int
	isConnected          bool
	mu                   sync.RWMutex
	writeGate            chan struct{}
	// stopped is closed by Close to make a pending reconnect loop give up.
	stopped       chan struct{}
	stopOnce      sync.Once
	policyRelease func()
}

func NewWebsocketClient(url string) *WebsocketClient {
	return &WebsocketClient{url: url, stopped: make(chan struct{}), writeGate: make(chan struct{}, 1)}
}

// NewWebsocketClientWithHandshake preserves and validates headers across reconnects.
func NewWebsocketClientWithHandshake(url string, headers, expectedHeaders http.Header) *WebsocketClient {
	client := NewWebsocketClient(url)
	client.headers, client.expectedHeaders = headers.Clone(), expectedHeaders.Clone()
	return client
}

func (w *WebsocketClient) Connect(ctx context.Context) error {
	w.disconnect(ctx)

	select {
	case <-w.stopped:
		GetLogger().Info(ctx, "websocket client closed, skip connect")
		return fmt.Errorf("websocket client is closed")
	default:
	}

	parsed, parseErr := url.Parse(w.url)
	if parseErr != nil {
		return parseErr
	}
	connectionParent := ctx
	dialer := *websocket.DefaultDialer
	release := func() {}
	if network.LocalURL(parsed) {
		dialer.Proxy = nil
		dialer.NetDialContext = network.DialLocal
	} else {
		var err error
		ctx, release, err = network.Default.Begin(ctx)
		if err != nil {
			return err
		}
	}
	conn, response, dialErr := dialer.DialContext(ctx, w.url, w.headers)
	if dialErr != nil {
		release()
		return dialErr
	}
	for name, values := range w.expectedHeaders {
		if len(values) != 1 || response.Header.Get(name) != values[0] {
			conn.Close()
			release()
			return fmt.Errorf("%w: missing expected %s header", ErrWebsocketHandshake, name)
		}
	}

	if ctx.Err() != nil {
		conn.Close()
		release()
		return ctx.Err()
	}
	stopPolicy := context.AfterFunc(ctx, func() { _ = conn.Close() })
	cleanup := func() { stopPolicy(); release() }
	cancelReceiveMsgChan := make(chan struct{})
	w.mu.Lock()
	select {
	case <-w.stopped:
		w.mu.Unlock()
		conn.Close()
		cleanup()
		return fmt.Errorf("websocket client is closed")
	default:
	}
	w.policyRelease = cleanup
	w.conn = conn
	w.cancelReceiveMsgChan = cancelReceiveMsgChan
	w.isConnected = true
	w.mu.Unlock()

	Go(ctx, "receive websocket msg", func() {
		w.receiveMsg(connectionParent, conn, cancelReceiveMsgChan)
	})

	Go(ctx, "ping websocket server", func() {
		w.ping(connectionParent, conn, cancelReceiveMsgChan)
	})

	return nil
}

func (w *WebsocketClient) IsConnected() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.isConnected
}

func (w *WebsocketClient) ping(ctx context.Context, conn *websocket.Conn, cancelReceiveMsgChan <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			_ = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second))
		case <-cancelReceiveMsgChan:
			GetLogger().Info(ctx, "disconnect signal received, stop pinging")
			return
		case <-w.stopped:
			GetLogger().Info(ctx, "websocket client closed, stop pinging")
			return
		}
	}
}

func (w *WebsocketClient) receiveMsg(ctx context.Context, conn *websocket.Conn, cancelReceiveMsgChan <-chan struct{}) {
	for {
		select {
		case <-cancelReceiveMsgChan:
			GetLogger().Info(ctx, "disconnect signal received, stop receiving message")
			return
		default:
			messageType, messageData, err := conn.ReadMessage()
			if err != nil {
				select {
				case <-cancelReceiveMsgChan:
					return
				case <-w.stopped:
					return
				default:
				}
				w.reconnect(ctx, fmt.Sprintf("failed to read message from websocket server (%s)", err.Error()))
				return
			}

			if messageType == websocket.TextMessage {
				if w.onReceiveMsg != nil {
					w.onReceiveMsg(messageData)
				}
			}
		}
	}
}

// Close permanently shuts down the client: the receive goroutine exits and any
// pending reconnect loop gives up instead of retrying the old address forever.
// It is used when the underlying host process is stopped or replaced.
func (w *WebsocketClient) Close(ctx context.Context) {
	w.stopOnce.Do(func() {
		close(w.stopped)
	})
	w.disconnect(ctx)
}

func (w *WebsocketClient) reconnect(ctx context.Context, reason string) {
	for {
		if network.Check(w.url) != nil {
			w.disconnect(ctx)
			return
		}
		GetLogger().Info(ctx, fmt.Sprintf("%s, try reconnecting", reason))
		connErr := w.Connect(ctx)
		if connErr == nil {
			GetLogger().Info(ctx, "reconnected websocket")
			w.reconnectCount = 0
			return
		}

		GetLogger().Error(ctx, fmt.Sprintf("connect websocket failed: %s", connErr))
		if w.reconnectCount > 10 {
			w.reconnectCount = w.reconnectCount * 2
		} else {
			w.reconnectCount++
		}
		GetLogger().Error(ctx, fmt.Sprintf("try to reconnect in %ds", w.reconnectCount))
		select {
		case <-time.After(time.Second * time.Duration(w.reconnectCount)):
		case <-w.stopped:
			GetLogger().Info(ctx, "websocket client closed, stop reconnecting")
			return
		}
	}
}

func (w *WebsocketClient) Send(ctx context.Context, data []byte) error {
	_, err := w.SendWithLifetime(ctx, data)
	return err
}

// SendWithLifetime returns the disconnect signal for the exact socket used for this frame.
func (w *WebsocketClient) SendWithLifetime(ctx context.Context, data []byte) (<-chan struct{}, error) {
	select {
	case w.writeGate <- struct{}{}:
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	defer func() { <-w.writeGate }()

	w.mu.RLock()
	conn, disconnected := w.conn, w.cancelReceiveMsgChan
	w.mu.RUnlock()
	if conn == nil {
		return nil, fmt.Errorf("websocket client is not connected")
	}
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	deadline := time.Now().Add(5 * time.Second)
	if requested, ok := ctx.Deadline(); ok && requested.Before(deadline) {
		deadline = requested
	}
	_ = conn.SetWriteDeadline(deadline)
	defer conn.SetWriteDeadline(time.Time{})
	return disconnected, conn.WriteMessage(websocket.TextMessage, data)
}

func (w *WebsocketClient) disconnect(ctx context.Context) {
	w.mu.Lock()
	if w.cancelReceiveMsgChan == nil && w.conn == nil && !w.isConnected {
		w.mu.Unlock()
		return
	}

	GetLogger().Info(ctx, "disconnecting existing websocket client")
	cancelReceiveMsgChan := w.cancelReceiveMsgChan
	conn := w.conn
	cleanup := w.policyRelease
	w.policyRelease = nil
	w.cancelReceiveMsgChan = nil
	w.conn = nil
	w.isConnected = false
	w.mu.Unlock()

	if cancelReceiveMsgChan != nil {
		close(cancelReceiveMsgChan)
	}
	if cleanup != nil {
		cleanup()
	}
	if conn != nil {
		conn.Close()
	}
}

func (w *WebsocketClient) OnMessage(ctx context.Context, callback func(data []byte)) {
	w.onReceiveMsg = callback
}

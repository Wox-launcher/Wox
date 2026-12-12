package host

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/stretchr/testify/require"
	"net"
	"testing"
	"time"
	"wox/internal/localipc"
	"wox/util"
)

// Prove that partial headers, invalid credentials and oversized proofs fail closed.
func TestHostIPCHandshake(t *testing.T) {
	for _, mode := range []string{"truncated", "bad secret", "oversized", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			listener, err := localipc.ListenPrivate(t.TempDir())
			require.NoError(t, err)
			defer listener.Close()
			host := &IPCHost{}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- host.acceptHost(ctx, listener, "proof") }()
			peer, err := localipc.DialAddress(ctx, listener.Addr().String())
			require.NoError(t, err)
			defer peer.Close()
			switch mode {
			case "truncated":
				_, err = peer.Write([]byte{1})
				peer.Close()
			case "bad secret":
				_, err = peer.Write(append(binary.LittleEndian.AppendUint32(nil, 5), "wrong"...))
			case "oversized":
				_, err = peer.Write(binary.LittleEndian.AppendUint32(nil, 1<<30))
			case "cancel":
				cancel()
			}
			require.NoError(t, err)
			err = <-done
			require.Error(t, err)
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation lost: %v", err)
			}
			require.Nil(t, host.hostClient())
		})
	}
}

// One closed peer releases all pending calls waiting on its lifetime channel.
func TestHostIPCConnectionLifetime(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	client := &ipcClient{conn: a, done: make(chan struct{}), writer: make(chan struct{}, 1)}
	defer client.Close(t.Context())
	received := make(chan string, 1)
	go func() { frame, _ := readFrame(b, maxHostFrame); received <- string(frame) }()
	done, err := client.SendWithLifetime(t.Context(), []byte("hello 世界"))
	require.NoError(t, err)
	require.Equal(t, "hello 世界", <-received)
	client.Close(t.Context())
	client.Close(t.Context())
	<-done
	require.False(t, client.IsConnected())
}

// Use the same framed transport for callback, cancellation and lifetime fixtures.
func newIPCTestPeer(t *testing.T) (*IPCHost, *ipcClient) {
	t.Helper()
	parent, child := net.Pipe()
	host := &IPCHost{host: requestTestRuntime{}, requestMap: util.NewHashMap[string, chan JsonRpcResponse]()}
	host.attachHost(t.Context(), parent)
	peer := &ipcClient{conn: child, done: make(chan struct{}), writer: make(chan struct{}, 1)}
	t.Cleanup(func() { peer.Close(context.Background()); host.hostClient().Close(context.Background()) })
	return host, peer
}

func readTestRPC(peer *ipcClient, target any) error {
	data, err := readFrame(peer.conn, maxHostFrame)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func writeTestRPC(peer *ipcClient, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return peer.Send(context.Background(), data)
}

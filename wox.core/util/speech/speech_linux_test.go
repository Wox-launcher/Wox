//go:build linux

package speech

import (
	"bufio"
	"context"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSSIPBackendListAndSpeak(t *testing.T) {
	sockPath := filepath.Join(t.TempDir(), "speechd.sock")
	ln, err := net.Listen("unix", sockPath)
	require.NoError(t, err)
	defer ln.Close()

	go func() {
		for {
			conn, aErr := ln.Accept()
			if aErr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, rErr := r.ReadString('\n')
					if rErr != nil {
						return
					}
					cmd := strings.TrimSpace(line)
					switch {
					case strings.HasPrefix(cmd, "SET "):
						_, _ = c.Write([]byte("200 OK\r\n"))
					case cmd == "LIST SYNTHESIS_VOICES":
						_, _ = c.Write([]byte("249-en_voice\ten-US\tnone\r\n249-zh_voice\tzh-CN\tnone\r\n249 OK VOICE LIST SENT\r\n"))
					case cmd == "SPEAK":
						_, _ = c.Write([]byte("225-1\r\n225 OK MESSAGE QUEUED\r\n"))
						for {
							bodyLine, bErr := r.ReadString('\n')
							if bErr != nil {
								return
							}
							if strings.TrimSpace(bodyLine) == "." {
								break
							}
						}
						_, _ = c.Write([]byte("701-1\r\n701 BEGIN\r\n702-1\r\n702 END\r\n"))
						return
					default:
						_, _ = c.Write([]byte("200 OK\r\n"))
					}
				}
			}(conn)
		}
	}()

	b := &ssipBackend{socketPath: sockPath}
	require.True(t, b.Supported())

	voices, err := b.ListVoices(context.Background(), "zh")
	require.NoError(t, err)
	require.Len(t, voices, 1)
	assert.Equal(t, "zh_voice", voices[0].ID)

	events := make(chan EventType, 4)
	err = b.Speak(context.Background(), "t1", SpeakOptions{Text: "hello\n.world", Volume: 1.0}, Callbacks{
		OnEvent: func(ev EventType, _ string) {
			events <- ev
		},
	})
	require.NoError(t, err)

	var got []EventType
	for len(got) < 2 {
		select {
		case ev := <-events:
			got = append(got, ev)
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for SSIP events, got %v", got)
		}
	}
	assert.Equal(t, []EventType{EventStarted, EventCompleted}, got)
}

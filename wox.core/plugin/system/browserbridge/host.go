// Package browserbridge implements the private transport for Wox browser extensions.
package browserbridge

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"wox/internal/localipc"
)

const Name = "com.woxlauncher.browser"
const chromeOrigin = "chrome-extension://bjbkdpjdnagiongdfemjhepkkglnailh/"
const firefoxID = "wox@woxlauncher.com"

// IsHostInvocation recognizes the distinct argument conventions used by Chromium and Gecko.
func IsHostInvocation(args []string) bool {
	return len(args) >= 1 && strings.TrimSuffix(args[0], "/") == strings.TrimSuffix(chromeOrigin, "/") ||
		len(args) >= 2 && filepath.Base(args[0]) == Name+".json" && args[1] == firefoxID
}

// RunHost relays the browser's native frames unchanged. Exiting on either EOF
// lets a browser shutdown release the Core session and a Core restart disconnect the extension.
func RunHost(dataDir string) error {
	conn, err := localipc.Dial(dataDir, Name)
	if err != nil {
		return err
	}
	defer conn.Close()
	done := make(chan error, 2)
	go func() { _, err := io.Copy(conn, os.Stdin); done <- err }()
	go func() { _, err := io.Copy(os.Stdout, conn); done <- err }()
	return <-done
}

// ReadMessage bounds allocation before reading the browser-controlled payload.
func ReadMessage(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	length := binary.NativeEndian.Uint32(header[:])
	if length == 0 || length > 16<<20 {
		return nil, errors.New("invalid browser message length")
	}
	data := make([]byte, length)
	_, err := io.ReadFull(r, data)
	return data, err
}

// WriteMessage respects the one MiB native-host-to-browser message limit.
func WriteMessage(w io.Writer, data []byte) error {
	if len(data) == 0 || len(data) > 1<<20 {
		return errors.New("invalid host message length")
	}
	var header [4]byte
	binary.NativeEndian.PutUint32(header[:], uint32(len(data)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

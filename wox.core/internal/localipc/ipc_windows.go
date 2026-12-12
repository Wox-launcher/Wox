package localipc

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Include the user and data directory so side-by-side instances remain independent.
func pipe(dataDir, service string) (string, string, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", "", err
	}
	sid := user.User.Sid.String()
	hash := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dataDir))))
	return fmt.Sprintf(`\\.\pipe\Wox-%s-%x-%s`, sid, hash[:12], service), sid, nil
}

func Listen(dataDir, service string) (net.Listener, error) {
	return listen(dataDir, service, true)
}

func listen(dataDir, service string, _ bool) (net.Listener, error) {
	addr, sid, err := pipe(dataDir, service)
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(addr, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + sid + ")"})
}

func Dial(dataDir, service string) (net.Conn, error) {
	addr, _, err := pipe(dataDir, service)
	if err != nil {
		return nil, err
	}
	timeout := 2 * time.Second
	return winio.DialPipe(addr, &timeout)
}

func DialAddress(ctx context.Context, address string) (net.Conn, error) {
	if !strings.HasPrefix(address, `\\.\pipe\Wox-`) {
		return nil, errors.New("invalid local pipe")
	}
	return winio.DialPipeContext(ctx, address)
}

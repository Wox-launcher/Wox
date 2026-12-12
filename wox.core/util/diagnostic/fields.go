// Package diagnostic projects untrusted runtime values onto fields suitable for logs.
package diagnostic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os/exec"
	"strings"
	"syscall"
)

type PathClass string

const (
	PathMissing  PathClass = "empty"
	PathNetwork  PathClass = "network"
	PathAbsolute PathClass = "absolute"
	PathRelative PathClass = "relative"
)

// PathKind classifies paths lexically, including Windows paths seen in imports on Unix.
func PathKind(path string) PathClass {
	switch {
	case path == "":
		return PathMissing
	case strings.HasPrefix(path, `\\?\UNC\`):
		return PathNetwork
	case strings.HasPrefix(path, `\\?\`), strings.HasPrefix(path, `\\.\`):
		return PathAbsolute
	case strings.HasPrefix(path, `\\`), strings.HasPrefix(path, "//"):
		return PathNetwork
	case path[0] == '/' || path[0] == '\\' || (len(path) >= 3 && path[1] == ':' && (path[2] == '/' || path[2] == '\\')):
		return PathAbsolute
	default:
		return PathRelative
	}
}

// ErrorKind keeps OS error codes, parser offsets and timeouts without formatting messages
// that may include file names, URLs, commands or serialized configuration.
func ErrorKind(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, fs.ErrPermission):
		return "permission_denied"
	case errors.Is(err, fs.ErrNotExist):
		return "not_found"
	case errors.Is(err, fs.ErrExist):
		return "already_exists"
	case errors.Is(err, fs.ErrInvalid):
		return "invalid"
	}
	var status interface{ HTTPStatusCode() int }
	if errors.As(err, &status) {
		return fmt.Sprintf("http_status(%d)", status.HTTPStatusCode())
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Sprintf("exit_code(%d)", exit.ExitCode())
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return "timeout"
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return fmt.Sprintf("invalid_json(offset=%d)", syntax.Offset)
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Sprintf("os_error(%d)", errno)
	}
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return fmt.Sprintf("%T", err)
}

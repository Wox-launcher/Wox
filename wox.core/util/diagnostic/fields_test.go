package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"testing"
)

func TestPathKind(t *testing.T) {
	for path, want := range map[string]PathClass{
		"": PathMissing, "relative/private.txt": PathRelative, "/home/private/a": PathAbsolute,
		`C:\private\file`: PathAbsolute, `\\server\private`: PathNetwork, `\\?\C:\private`: PathAbsolute, `\\?\UNC\server\private`: PathNetwork,
	} {
		if got := PathKind(path); got != want {
			t.Errorf("PathKind(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestErrorKind(t *testing.T) {
	const secret = "synthetic.private.example/private"
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("read %s: %w", secret, &os.PathError{Op: "open", Path: secret, Err: fs.ErrPermission}), "permission_denied"},
		{&url.Error{Op: "GET", URL: secret, Err: context.DeadlineExceeded}, "timeout"},
		{errors.New(secret), "*errors.errorString"},
	} {
		if got := ErrorKind(tc.err); got != tc.want {
			t.Errorf("ErrorKind = %s, want %s", got, tc.want)
		}
	}
}

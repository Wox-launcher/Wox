//go:build linux

package sys

import (
	"context"
	"testing"

	"github.com/godbus/dbus/v5"
)

type stubLogind struct {
	dbus.BusObject
	reply dbus.Call
}

// Only the read-only capability query is valid during command discovery.
func (s *stubLogind) CallWithContext(_ context.Context, method string, flags dbus.Flags, args ...any) *dbus.Call {
	if method != "org.freedesktop.login1.Manager.CanHibernate" || flags != 0 || len(args) != 0 {
		panic("unexpected logind call: " + method)
	}
	return &s.reply
}

// TestCanHibernate exercises logind replies without touching the host power state.
func TestCanHibernate(t *testing.T) {
	for _, tc := range []struct {
		answer string
		err    error
		want   bool
	}{
		{"yes", nil, true},
		{"challenge", nil, true},
		{"no", nil, false},
		{"na", nil, false},
		{"inhibited", nil, false},
		{"unknown", nil, false},
		{"", context.DeadlineExceeded, false},
	} {
		manager := &stubLogind{reply: dbus.Call{Body: []any{tc.answer}, Err: tc.err}}
		if got := canHibernate(t.Context(), manager); got != tc.want {
			t.Errorf("CanHibernate(%q, %v) = %v, want %v", tc.answer, tc.err, got, tc.want)
		}
	}
}

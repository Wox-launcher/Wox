package autostart

import (
	"errors"
	"testing"
)

// Exercise consent, idempotency and native failures without touching the user's login items.
func TestLoginItemChange(t *testing.T) {
	failure := errors.New("registration denied")
	for _, tc := range []struct {
		name               string
		before, after      Status
		enable, call       bool
		nativeErr, wantErr error
	}{
		{"first registration", NotFound, Enabled, true, true, nil, nil},
		{"already registered", Enabled, Enabled, true, false, nil, nil},
		{"already removed", Disabled, Disabled, false, false, nil, nil},
		{"remove", Enabled, Disabled, false, true, nil, nil},
		{"consent revoked", RequiresApproval, RequiresApproval, true, false, nil, ErrRequiresApproval},
		{"approval requested", Disabled, RequiresApproval, true, true, failure, ErrRequiresApproval},
		{"concurrent registration", Disabled, Enabled, true, true, failure, nil},
		{"registration failed", Disabled, Disabled, true, true, failure, failure},
		{"removal failed", Enabled, Enabled, false, true, failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.before
			called := false
			entry := registration{status: status, write: func(enable bool) (func() error, error) {
				if enable != tc.enable || called {
					t.Fatal("unexpected native request")
				}
				called = true
				status = tc.after
				return nil, tc.nativeErr
			}}
			err := entry.update(tc.enable, func() (Status, error) { return status, nil }, nil)
			if called != tc.call || !errors.Is(err, tc.wantErr) {
				t.Fatalf("called=%t, error=%v", called, err)
			}
		})
	}
}

// A successful API call alone does not mean that the login item is enabled.
func TestLoginItemVerifiesStatus(t *testing.T) {
	for _, status := range []Status{Disabled, Unavailable} {
		entry := registration{status: status, write: func(bool) (func() error, error) {
			if status == Unavailable {
				t.Fatal("unbundled process attempted to register")
			}
			return nil, nil
		}}
		err := entry.update(true, func() (Status, error) { return status, nil }, nil)
		if err == nil {
			t.Fatal("reported success without an enabled service")
		}
	}
}

// Native state must be restored when verification or the database write fails.
func TestAutostartRollback(t *testing.T) {
	failure := errors.New("test failure")
	for _, tc := range []struct {
		name               string
		after              Status
		readErr            error
		wantSave, wantUndo bool
	}{
		{"read failed", Unavailable, failure, false, true},
		{"registration did not stick", Disabled, nil, false, true},
		{"approval pending", RequiresApproval, nil, false, false},
		{"database failed", Enabled, nil, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			saved, undone := false, false
			entry := registration{status: Disabled, write: func(bool) (func() error, error) {
				return func() error { undone = true; return nil }, nil
			}}
			err := entry.update(true, func() (Status, error) { return tc.after, tc.readErr }, func() error {
				saved = true
				return failure
			})
			if err == nil || saved != tc.wantSave || undone != tc.wantUndo {
				t.Fatalf("err=%v saved=%t undone=%t", err, saved, undone)
			}
		})
	}
}

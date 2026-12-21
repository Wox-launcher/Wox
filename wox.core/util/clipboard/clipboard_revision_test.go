package clipboard

import (
	"errors"
	"testing"
)

func TestClipboardRevisionAndWriteIfUnchanged(t *testing.T) {
	rev1, supported := Revision()
	if !supported {
		t.Skip("clipboard revision unsupported in this environment")
	}
	if rev1 == "" {
		t.Fatal("expected non-empty revision token")
	}

	// Mismatched revision must skip without executing writeFn.
	called := false
	written, ok, current, err := WriteIfUnchanged("wox-cb:mismatch", func() error {
		called = true
		return nil
	})
	if err != nil || !ok || written || called {
		t.Fatalf("unexpected mismatch result: written=%v ok=%v called=%v err=%v", written, ok, called, err)
	}
	if current != rev1 {
		t.Fatalf("expected current=%q, got %q", rev1, current)
	}

	// Matching revision executes writeFn and advances revision.
	written, ok, rev2, err := WriteIfUnchanged(rev1, func() error {
		called = true
		return nil
	})
	if err != nil || !ok || !written || !called {
		t.Fatalf("unexpected match result: written=%v ok=%v called=%v err=%v", written, ok, called, err)
	}
	if rev2 == "" || rev2 == rev1 {
		t.Fatalf("expected revision to advance from %q, got %q", rev1, rev2)
	}

	// Using the stale rev1 must now skip.
	called = false
	written, ok, current, err = WriteIfUnchanged(rev1, func() error {
		called = true
		return nil
	})
	if err != nil || !ok || written || called || current != rev2 {
		t.Fatalf("expected stale write to skip with current=%q, got written=%v ok=%v called=%v current=%q err=%v", rev2, written, ok, called, current, err)
	}

	// Failed writeFn propagates error and leaves revision unchanged.
	sentinel := errors.New("write failed")
	written, ok, current, err = WriteIfUnchanged(rev2, func() error {
		return sentinel
	})
	if !errors.Is(err, sentinel) || written || !ok || current != rev2 {
		t.Fatalf("expected error propagation, got written=%v ok=%v current=%q err=%v", written, ok, current, err)
	}
}

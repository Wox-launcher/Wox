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
	written, ok, current, err := WriteIfUnchanged("wox-cb:mismatch", func(_ *ConditionalWriter) error {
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
	written, ok, rev2, err := WriteIfUnchanged(rev1, func(_ *ConditionalWriter) error {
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
	written, ok, current, err = WriteIfUnchanged(rev1, func(_ *ConditionalWriter) error {
		called = true
		return nil
	})
	if err != nil || !ok || written || called || current != rev2 {
		t.Fatalf("expected stale write to skip with current=%q, got written=%v ok=%v called=%v current=%q err=%v", rev2, written, ok, called, current, err)
	}

	// errClipboardChanged maps to skipped_changed without returning an error.
	written, ok, current, err = WriteIfUnchanged(rev2, func(_ *ConditionalWriter) error {
		return errClipboardChanged
	})
	if err != nil || !ok || written || current != rev2 {
		t.Fatalf("expected errClipboardChanged to skip cleanly, got written=%v ok=%v current=%q err=%v", written, ok, current, err)
	}

	// Failed writeFn propagates error and leaves revision unchanged.
	sentinel := errors.New("write failed")
	written, ok, current, err = WriteIfUnchanged(rev2, func(_ *ConditionalWriter) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) || written || !ok || current != rev2 {
		t.Fatalf("expected error propagation, got written=%v ok=%v current=%q err=%v", written, ok, current, err)
	}
}

func TestWriteIfUnchangedSkipsConcurrentClipboardChange(t *testing.T) {
	if SequenceNumber() == 0 {
		t.Skip("platform does not expose a clipboard sequence counter")
	}
	previous, readErr := Read()
	if readErr == nil {
		t.Cleanup(func() {
			_ = Write(previous)
		})
	}
	if err := WriteText("initial"); err != nil {
		t.Fatalf("seed clipboard: %v", err)
	}
	rev1, supported := Revision()
	if !supported {
		t.Skip("clipboard revision unsupported")
	}

	written, ok, rev2, err := WriteIfUnchanged(rev1, func(writer *ConditionalWriter) error {
		// Simulate another process updating the clipboard after revisionMu check but before write.
		if writeErr := writeTextData("concurrent"); writeErr != nil {
			return writeErr
		}
		return writer.WriteText("stale")
	})
	if err != nil || !ok || written {
		t.Fatalf("expected concurrent write to skip, got written=%v ok=%v err=%v", written, ok, err)
	}
	if rev2 == "" || rev2 == rev1 {
		t.Fatalf("expected revision to advance past %q, got %q", rev1, rev2)
	}
	got, err := ReadText()
	if err != nil || got != "concurrent" {
		t.Fatalf("expected concurrent text to be preserved, got %q err=%v", got, err)
	}
}

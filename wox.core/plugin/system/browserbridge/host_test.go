package browserbridge

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeFrames(t *testing.T) {
	var wire bytes.Buffer
	for _, text := range []string{`{"method":"ready"}`, `{"method":"tabs","data":[]}`} {
		if err := WriteMessage(&wire, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{`{"method":"ready"}`, `{"method":"tabs","data":[]}`} {
		got, err := ReadMessage(&wire)
		if err != nil || string(got) != want {
			t.Fatalf("frame = %q, %v", got, err)
		}
	}
	if _, err := ReadMessage(bytes.NewReader(binary.NativeEndian.AppendUint32(nil, 16<<20+1))); err == nil {
		t.Fatal("accepted oversized frame")
	}
	if _, err := ReadMessage(bytes.NewReader([]byte{1, 0})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("partial header: %v", err)
	}
}

func TestManifestAllowlistAndRefresh(t *testing.T) {
	for _, firefox := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, Name+".json")
		for _, exe := range []string{"/old/Wox", "/new/Wox"} {
			if err := writeManifest(dir, exe, firefox, true); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var m manifest
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			if m.Path != exe || m.Name != Name || m.Type != "stdio" {
				t.Fatalf("unexpected manifest %+v", m)
			}
			if firefox {
				if len(m.AllowedOrigins) != 0 || len(m.AllowedExtensions) != 1 || m.AllowedExtensions[0] != firefoxID {
					t.Fatalf("Firefox allowlist: %+v", m)
				}
			} else if len(m.AllowedExtensions) != 0 || len(m.AllowedOrigins) != 1 || m.AllowedOrigins[0] != chromeOrigin {
				t.Fatalf("Chromium allowlist: %+v", m)
			}
		}
		if err := writeManifest(dir, "", firefox, false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("manifest remains: %v", err)
		}
	}
}

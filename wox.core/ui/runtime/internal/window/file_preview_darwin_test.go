//go:build darwin

package window

import (
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

// Querying Preview extensions must inspect metadata without launching any extension.
func TestQuickLookPreviewExtensionRegistry(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "Sample Preview.appex")
	if err := os.MkdirAll(filepath.Join(bundle, "Contents"), 0700); err != nil {
		t.Fatal(err)
	}
	info := map[string]any{"NSExtension": map[string]any{
		"NSExtensionAttributes": map[string]any{"QLSupportedContentTypes": []string{"org.example.preview-document", "org.example.preview-image"}},
	}}
	data, err := plist.Marshal(info, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), data, 0600); err != nil {
		t.Fatal(err)
	}
	row := "org.example.preview(1.0)\t" + bundle + "\n"
	if got := quickLookTypesFromRegistry("- " + row + "= " + row + "+ " + row + "unrecognized"); got != "org.example.preview-document\norg.example.preview-image" {
		t.Fatalf("unexpected types %q", got)
	}
	if got := quickLookTypesFromRegistry("- " + row + "! " + row); got != "" {
		t.Fatalf("disabled extension advertised types %q", got)
	}
}

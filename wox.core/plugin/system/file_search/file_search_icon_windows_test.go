package system

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wox/common"
	"wox/util/filesearch"
)

func TestExecutableResultUsesLazyPerFileIcon(t *testing.T) {
	path := `C:\Downloads\OfficeSetup.EXE`
	icon := resolveFileSearchResultIcon(context.Background(), filesearch.SearchResult{Path: path}, map[string]common.WoxImage{}, &fileSearchQueryDiagnostics{})
	payload, err := common.ParseWoxLazyLoadImagePayload(icon)
	if err != nil || payload.Source == nil || *payload.Source != common.NewWoxImageFileIcon(path) || payload.TargetSize != common.ResultListIconSize {
		t.Fatalf("expected a lazy per-file icon for %s, got %+v (error: %v)", path, payload, err)
	}
}

// TestIconContainerResultsUseLazyPerFileIcons ensures existing ICO files bypass
// thumbnails and DLL/ICO results never reuse another file's cached type artwork.
func TestIconContainerResultsUseLazyPerFileIcons(t *testing.T) {
	root := t.TempDir()
	for _, extension := range []string{".dll", ".DLL", ".ico", ".IcO"} {
		t.Run(extension, func(t *testing.T) {
			cachedTypeIcon := common.NewWoxImageAbsolutePath("cached-type-icon.png")
			fileTypeIcons := map[string]common.WoxImage{strings.ToLower(extension): cachedTypeIcon}
			for _, name := range []string{"first", "second"} {
				path := filepath.Join(root, name+extension)
				// Query construction must not decode the file; extraction happens later.
				if err := os.WriteFile(path, []byte("defer native icon extraction"), 0600); err != nil {
					t.Fatal(err)
				}
				diagnostics := &fileSearchQueryDiagnostics{}
				icon := resolveFileSearchResultIcon(context.Background(), filesearch.SearchResult{Path: path}, fileTypeIcons, diagnostics)
				payload, err := common.ParseWoxLazyLoadImagePayload(icon)
				if err != nil || payload.Source == nil || *payload.Source != common.NewWoxImageFileIcon(path) || payload.TargetSize != common.ResultListIconSize {
					t.Fatalf("expected a lazy per-file icon for %s, got %+v (error: %v)", path, payload, err)
				}
				if diagnostics.thumbnailCount != 0 || diagnostics.statCount != 0 {
					t.Fatalf("icon query performed thumbnail or file probes: %+v", diagnostics)
				}
			}
			if fileTypeIcons[strings.ToLower(extension)] != cachedTypeIcon {
				t.Fatal("per-file artwork replaced the shared file-type icon")
			}
		})
	}
}

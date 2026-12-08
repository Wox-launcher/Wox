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

// TestOrdinaryFileResultsDeferTypeIcons verifies query construction does no
// filesystem work even for missing documents, images and extensionless files.
func TestOrdinaryFileResultsDeferTypeIcons(t *testing.T) {
	cache := map[string]common.WoxImage{}
	for _, extension := range []string{".pdf", ".PDF", ".txt", ".png", ".svg", ""} {
		path := filepath.Join(t.TempDir(), "missing"+extension)
		diagnostics := &fileSearchQueryDiagnostics{}
		icon := resolveFileSearchResultIcon(t.Context(), filesearch.SearchResult{Path: path}, cache, diagnostics)
		if extension == ".png" || extension == ".svg" {
			payload, err := common.ParseWoxLazyLoadImagePayload(icon)
			if err != nil || payload.Source == nil || *payload.Source != common.NewWoxImageAbsolutePath(path) {
				t.Fatalf("unexpected thumbnail: %+v (%v)", payload, err)
			}
		} else if want := common.NewWoxImageFileTypeIcon(extension); icon != want {
			t.Fatalf("expected the shared type source before result conversion, got %+v", icon)
		}
		if diagnostics.statCount != 0 {
			t.Fatal("query probed the file")
		}
	}
	if len(cache) != 3 {
		t.Fatalf("expected shared PDF, TXT and extensionless markers, got %d", len(cache))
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

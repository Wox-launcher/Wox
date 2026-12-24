package launcher

import (
	"context"
	"os"

	"wox/util/filesearch/directoryread"
	"wox/util/pathquery"
)

// A path can be shared by results with different hidden-file settings. Keep the
// alternate listing only when needed, so a toggle never reuses the wrong counts.
type folderPreviewContent struct {
	Entries     []folderPreviewEntry
	FolderCount int
	FileCount   int
	WithHidden  *folderPreviewContent
}

type folderPreviewEntry struct {
	Name    string
	Size    int64
	IsDir   bool
	HasSize bool
}

// inspectFolderPreview sorts the entire level before publishing any rows. The
// bulk reader provides sizes on macOS without a separate stat for each file.
func inspectFolderPreview(ctx context.Context, path string, info os.FileInfo) filePreviewContent {
	content := filePreviewContent{Kind: filePreviewFolder, Path: path, Modified: info.ModTime(), TypeLabel: "Folder"}
	entries, err := directoryread.ReadDir(ctx, path)
	if err != nil {
		return filePreviewContent{Kind: filePreviewError, Path: path, Text: "i18n:ui_file_preview_folder_read_failed"}
	}
	pathquery.SortChildren(entries)
	all := folderPreviewContent{Entries: make([]folderPreviewEntry, 0, len(entries))}
	var visible *folderPreviewContent
	for index, entry := range entries {
		if ctx.Err() != nil {
			return filePreviewContent{}
		}
		hidden := pathquery.IsHiddenChild(entry.Name())
		if hidden && visible == nil {
			visible = &folderPreviewContent{Entries: make([]folderPreviewEntry, index, len(entries)), FolderCount: all.FolderCount, FileCount: all.FileCount}
			copy(visible.Entries, all.Entries)
		}
		item := folderPreviewEntry{Name: entry.Name(), IsDir: entry.IsDir()}
		if !item.IsDir {
			if stat, err := entry.Info(); err == nil {
				item.Size, item.HasSize = stat.Size(), true
			}
		}
		all.appendEntry(item)
		if visible != nil && !hidden {
			visible.appendEntry(item)
		}
	}
	content.Folder = all
	if visible != nil {
		visible.WithHidden = &all
		content.Folder = *visible
	}
	return content
}

// appendEntry keeps counts in sync with the rows represented by each visibility mode.
func (folder *folderPreviewContent) appendEntry(item folderPreviewEntry) {
	folder.Entries = append(folder.Entries, item)
	if item.IsDir {
		folder.FolderCount++
	} else {
		folder.FileCount++
	}
}

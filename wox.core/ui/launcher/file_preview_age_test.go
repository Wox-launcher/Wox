package launcher

import (
	"testing"
	"time"
)

func TestFilePreviewAge(t *testing.T) {
	const day = 24 * time.Hour
	for _, tc := range []struct {
		elapsed time.Duration
		unit    string
		count   int64
	}{
		{-time.Minute, "now", 0}, {0, "now", 0}, {59 * time.Second, "seconds", 59},
		{time.Minute, "minutes", 1}, {time.Hour, "hours", 1}, {3 * day, "days", 3},
		{21 * day, "weeks", 3}, {240 * day, "months", 8}, {730 * day, "years", 2},
	} {
		if got := previewAge(tc.elapsed); got.key != "i18n:snapshot_age_"+tc.unit || got.count != tc.count {
			t.Errorf("%s: %+v", tc.elapsed, got)
		}
	}
}

func TestFilePreviewModifiedTag(t *testing.T) {
	const path = "/Documents/Notes.txt"
	modified := time.Now().Add(-75 * time.Hour).Truncate(time.Second)
	file := filePreviewContent{Path: path, Modified: modified, Tags: []previewTag{{Label: "TXT"}, {Label: "2.3 KB"}, {Label: "UTF-8"}}}
	app := bindTestApp(&App{
		filePreview: filePreviewController{filePreviews: map[string]filePreviewContent{path: file}},
		language:    languageCatalog{translations: map[string]string{"snapshot_age_days": "%d 天前", "ui_file_preview_property_modified": "修改时间"}},
	})
	preview := queryPreview{PreviewType: "file", PreviewData: path}
	tags := app.previews.previewBodyTags(preview)
	if len(tags) != 5 || tags[1].Label != "2.3 KB" || tags[2].Label != "3 天前" || tags[2].Tooltip != "修改时间 · "+modified.Format(time.DateTime) || tags[3].Label != "UTF-8" || tags[4].Tooltip != path {
		t.Fatalf("tags = %+v", tags)
	}
	file.Modified = time.Time{}
	app.filePreview.filePreviews[path] = file
	if tags := app.previews.previewBodyTags(preview); len(tags) != 4 || tags[2].Label != "UTF-8" {
		t.Fatalf("missing timestamp: %+v", tags)
	}
}

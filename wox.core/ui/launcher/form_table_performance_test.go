package launcher

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func BenchmarkWebSearchFormTableFrame(b *testing.B) {
	const rowCount = 25
	rows := make([]map[string]any, rowCount)
	images := map[string]*woxui.Image{}
	for i := 0; i < rowCount; i++ {
		payload := make([]byte, 12*1024)
		payload[0] = byte(i)
		payload[len(payload)-1] = byte(i + 1)
		dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(payload)
		icon := woxImage{ImageType: "base64", ImageData: dataURI}
		key, _, _ := imageAppearanceCacheKey(icon, nil, 24, 24, false, nil)
		images[key] = &woxui.Image{Width: 24, Height: 24}
		rows[i] = map[string]any{
			"Icon":    icon,
			"Keyword": fmt.Sprintf("ws%02d", i),
			"Title":   fmt.Sprintf("Search engine %02d for {wox:parameter?name=query}", i),
		}
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		b.Fatal(err)
	}
	definition := formDefinition{
		Type: "table",
		Value: formDefinitionValue{
			Key:           "webSearches",
			MaxHeight:     500,
			SortColumnKey: "Keyword",
			SortOrder:     "asc",
			Columns: []formTableColumn{
				{Key: "Icon", Label: "Icon", Type: "woxImage", Width: 40},
				{Key: "Keyword", Label: "Keyword", Type: "text", Width: 70},
				{Key: "Title", Label: "Title", Type: "text"},
			},
		},
	}
	form := newFormFieldsState([]formDefinition{definition}, map[string]string{"webSearches": string(raw)}, true)
	fields := snapshotFormFieldsLocked(&form)
	app := bindTestApp(&App{
		language: languageCatalog{translations: map[string]string{}},
		imageStore: imageStore{
			images:           images,
			imageVariants:    map[string]string{},
			imageVariantKeys: map[string]string{},
			imageRequested:   map[string]string{},
			imageLastUsed:    map[string]uint64{},
			imageErrors:      map[string]string{},
		},
	})
	callbacks := formFieldCallbacks{idPrefix: "plugin-settings", imageScale: 1}
	theme := woxcomponent.ControlTheme{}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		props := app.formTables.formTableFieldProps(fields, callbacks, theme, 0, definition, 720, 0)
		return woxcomponent.WoxScrollView(woxcomponent.ScrollViewProps{
			Key: "settings-page-scroll", Width: 720, Height: 600,
			Content: launcherview.FormTableField(props), Theme: theme,
		})
	})
	host.AttachServices(formTableHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 720, Height: 600}, PixelSize: woxui.PixelSize{Width: 720, Height: 600}, Scale: 1}
	dl := &woxui.DisplayList{}
	// Warm up caches and retained tree state before measuring steady-state frames.
	host.Frame(dl, frame)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		host.Frame(&woxui.DisplayList{}, frame)
	}
}

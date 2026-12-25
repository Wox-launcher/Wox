package ui

import (
	"reflect"
	"testing"

	"wox/common/widget"
	"wox/plugin"
	"wox/ui/dto"
)

// TestPluginWidgetCatalogMetadata covers localization and OS filtering with no running provider.
func TestPluginWidgetCatalogMetadata(t *testing.T) {
	otherOS := "Windows"
	if plugin.IsAnySupportedInCurrentOS([]string{otherOS}) {
		otherOS = "Linux"
	}
	instance := &plugin.Instance{Metadata: plugin.Metadata{
		I18n: map[string]map[string]string{"en_US": {"playing": "Now playing", "summary": "Current track"}},
		Widgets: []widget.Declaration{
			{Id: "playing", Name: "i18n:playing", Description: "i18n:summary", Template: widget.Stats, PreviewMetrics: []widget.Metric{{Value: "12"}}},
			{Id: "other", Name: "Other platform", SupportedOS: []string{otherOS}},
		},
	}}
	item := dto.PluginDto{IsDisable: true, Widgets: instance.WidgetDeclarations(t.Context())}
	got := pluginCatalogItems([]dto.PluginDto{item})[0]
	want := []widget.Declaration{{Id: "playing", Name: "Now playing", Description: "Current track", Template: widget.Stats, PreviewMetrics: []widget.Metric{{Value: "12"}}}}
	if !got.IsDisable || !reflect.DeepEqual(got.Widgets, want) || instance.Metadata.Widgets[0].Name != "i18n:playing" {
		t.Fatalf("disabled provider widget declarations = %+v, want %+v and unchanged manifest", got.Widgets, want)
	}
}

// TestPluginDTOFieldParity guards against silently dropping shared metadata fields
// when either source schema grows. Reflection stays confined to the test binary.
func TestPluginDTOFieldParity(t *testing.T) {
	metadata := plugin.Metadata{}
	manifest := plugin.StorePluginManifest{}
	for _, source := range []any{&metadata, &manifest} {
		value := reflect.ValueOf(source).Elem()
		for i := 0; i < value.NumField(); i++ {
			field := value.Field(i)
			if !field.CanSet() {
				continue
			}
			switch field.Kind() {
			case reflect.String:
				field.SetString(value.Type().Field(i).Name + "-value")
			case reflect.Bool:
				field.SetBool(true)
			case reflect.Slice:
				field.Set(reflect.MakeSlice(field.Type(), 1, 1))
			}
		}
	}
	for _, tc := range []struct {
		name   string
		source any
		got    dto.PluginDto
	}{
		{"metadata", &metadata, pluginMetadataDTO(&metadata)},
		{"store", &manifest, storeManifestDTOs([]plugin.StorePluginManifest{manifest})[0]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source, target := reflect.ValueOf(tc.source).Elem(), reflect.ValueOf(tc.got)
			for i := 0; i < target.NumField(); i++ {
				name := target.Type().Field(i).Name
				from, to := source.FieldByName(name), target.Field(i)
				if !from.IsValid() || !from.Type().ConvertibleTo(to.Type()) {
					continue
				}
				if !reflect.DeepEqual(from.Convert(to.Type()).Interface(), to.Interface()) {
					t.Errorf("field %s was not preserved", name)
				}
				if from.Kind() == reflect.Slice && from.Pointer() != to.Pointer() {
					t.Errorf("field %s must retain its shared backing array", name)
				}
			}
		})
	}
}

// TestStoreManifestDTOEmptyValues preserves JSON-visible nil versus empty slices.
func TestStoreManifestDTOEmptyValues(t *testing.T) {
	for _, manifests := range [][]plugin.StorePluginManifest{nil, {}} {
		got := storeManifestDTOs(manifests)
		if got == nil || len(got) != 0 {
			t.Fatalf("empty catalog = %#v", got)
		}
	}
	for _, values := range [][]string{nil, {}} {
		got := storeManifestDTOs([]plugin.StorePluginManifest{{ScreenshotUrls: values, SupportedOS: values}})[0]
		if !reflect.DeepEqual(got.ScreenshotUrls, values) || !reflect.DeepEqual(got.SupportedOS, values) {
			t.Fatalf("store slice values changed: %#v", got)
		}
		metadata := plugin.Metadata{SupportedOS: values, TriggerKeywords: values}
		installed := pluginMetadataDTO(&metadata)
		if !reflect.DeepEqual(installed.SupportedOS, values) || !reflect.DeepEqual(installed.TriggerKeywords, values) {
			t.Fatalf("metadata slice values changed: %#v", installed)
		}
	}
}

func TestStoreManifestDTOStatistics(t *testing.T) {
	stars, downloads := 0, 42
	got := storeManifestDTOs([]plugin.StorePluginManifest{{StarCount: &stars, DownloadCount: &downloads}})[0]
	if got.StarCount == nil || *got.StarCount != 0 || got.DownloadCount == nil || *got.DownloadCount != 42 {
		t.Fatalf("statistics not preserved: %+v", got)
	}
}

func TestStoreManifestWidgetCatalogMetadata(t *testing.T) {
	otherOS := "Windows"
	if plugin.IsAnySupportedInCurrentOS([]string{otherOS}) {
		otherOS = "Linux"
	}
	manifest := plugin.StorePluginManifest{
		Id:   "store-demo",
		Name: "Store Demo",
		Widgets: []plugin.StorePluginWidget{
			{Id: "clock", Name: "i18n:widget_clock", Description: "i18n:widget_clock_desc", Template: widget.List},
			{Id: "other", Name: "Other OS", SupportedOS: []string{otherOS}},
		},
		I18n: map[string]map[string]string{
			"en_US": {
				"widget_clock":      "World Clock",
				"widget_clock_desc": "Multiple time zones",
			},
		},
	}
	item := storeManifestDTOs([]plugin.StorePluginManifest{manifest})[0]
	item.Widgets = manifest.WidgetDeclarations(t.Context())
	got := pluginCatalogItems([]dto.PluginDto{item})[0]
	want := []widget.Declaration{{Id: "clock", Name: "World Clock", Description: "Multiple time zones", Template: widget.List}}
	if !reflect.DeepEqual(got.Widgets, want) {
		t.Fatalf("store widget catalog items = %+v, want %+v", got.Widgets, want)
	}
}

package widget

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDesktopSizePresetAndLayerValidation(t *testing.T) {
	for _, p := range []DesktopSizePreset{"", DesktopSizeSmall, DesktopSizeMedium, DesktopSizeLarge, DesktopSizeExtraLargeTall} {
		if !p.Valid() {
			t.Fatalf("preset %q should be valid", p)
		}
	}
	if DesktopSizePreset("huge").Valid() {
		t.Fatal("unknown preset must be invalid")
	}
	if got := DesktopSizePreset("").Normalized(); got != DesktopSizeSmall {
		t.Fatalf("empty preset normalized to %q, want small", got)
	}
	w, h := DesktopSizeSmall.Dimensions()
	if w != 240 || h != 120 {
		t.Fatalf("small dims = %vx%v, want 240x120", w, h)
	}
	w, h = DesktopSizeMedium.Dimensions()
	if w != 360 || h != 180 {
		t.Fatalf("medium dims = %vx%v, want 360x180", w, h)
	}
	w, h = DesktopSizeLarge.Dimensions()
	if w != 360 || h != 340 {
		t.Fatalf("large dims = %vx%v, want 360x340", w, h)
	}
	w, h = DesktopSizeExtraLargeTall.Dimensions()
	if w != 360 || h != 532 {
		t.Fatalf("xlarge_tall dims = %vx%v, want 360x532", w, h)
	}

	if !DesktopLayer("").Valid() || !DesktopLayerDesktop.Valid() || !DesktopLayerTopmost.Valid() {
		t.Fatal("expected valid desktop layer values")
	}
	if DesktopLayer("overlay").Valid() {
		t.Fatal("unknown layer must be invalid")
	}
	if DesktopLayer("").Normalized() != DesktopLayerDesktop {
		t.Fatal("empty layer must default to desktop")
	}
}

func TestDesktopVirtualWidth(t *testing.T) {
	cases := []struct {
		width float64
		want  int
	}{
		{0, MinWidth},
		{-100, MinWidth},
		{120, MinWidth},
		{240, 4},
		{360, 6},
		{780, RowColumns},
		{1200, RowColumns},
	}
	for _, tc := range cases {
		if got := DesktopVirtualWidth(tc.width); got != tc.want {
			t.Fatalf("DesktopVirtualWidth(%v) = %d, want %d", tc.width, got, tc.want)
		}
	}
}

func TestCloneForDesktopIsolatesState(t *testing.T) {
	src := Instance{
		Id:        "home-1",
		PluginId:  "meters",
		WidgetId:  "ticker",
		Width:     12,
		Settings:  map[string]string{"symbol": "AAPL"},
		AutoPage:  AutoPageOnOpen,
		Snapshot:  &Snapshot{InstanceId: "home-1"},
		UpdatedAt: time.Now(),
	}
	cloned := CloneForDesktop(src, "desktop-1", true)
	if cloned.Id != "desktop-1" {
		t.Fatalf("cloned ID = %q, want desktop-1", cloned.Id)
	}
	if cloned.Snapshot != nil || !cloned.UpdatedAt.IsZero() {
		t.Fatal("cloned instance must clear cached snapshot and UpdatedAt")
	}
	if cloned.AutoPage != AutoPageOff {
		t.Fatalf("cloned AutoPage = %q, want off (on_open is unsupported on desktop)", cloned.AutoPage)
	}
	if !cloned.AutoRefresh || cloned.SizePreset != DesktopSizeSmall || cloned.Layer != DesktopLayerDesktop {
		t.Fatalf("unexpected defaults: %+v", cloned)
	}
	src.Settings["symbol"] = "MSFT"
	if cloned.Settings["symbol"] != "AAPL" {
		t.Fatal("cloned settings must be deep-copied")
	}
}

func TestDesktopLayoutJSONRoundTrip(t *testing.T) {
	layout := DesktopLayout{
		Enabled: true,
		Instances: []DesktopInstance{
			{
				Instance:    Instance{Id: "d1", PluginId: "p1", WidgetId: "w1", Width: 6, Settings: map[string]string{"a": "b"}},
				Position:    &DesktopPosition{X: -120, Y: 40, DisplayID: "mon-2"},
				SizePreset:  DesktopSizeLarge,
				Layer:       DesktopLayerTopmost,
				Locked:      true,
				AutoRefresh: true,
			},
		},
	}
	raw, err := json.Marshal(layout)
	if err != nil {
		t.Fatal(err)
	}
	var decoded DesktopLayout
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Enabled || len(decoded.Instances) != 1 || decoded.Index("d1") != 0 {
		t.Fatalf("unexpected decoded layout: %+v", decoded)
	}
	decoded.Remove(0)
	if len(decoded.Instances) != 0 {
		t.Fatal("Remove did not delete instance")
	}
}

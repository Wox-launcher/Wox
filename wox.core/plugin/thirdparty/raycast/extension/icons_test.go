package extension

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"wox/common"
	"wox/common/icons"
	"wox/util/svg"
)

// TestIconCatalog renders every SDK entry through the production SVG parser.
// Missing or blank geometry must fail even if the UI has a valid fallback.
func TestIconCatalog(t *testing.T) {
	data, err := os.ReadFile("runtime/src/icons.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog map[string][2]string
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	if len(catalog) != 563 {
		t.Fatalf("expected the 563 SDK 2.18.1 entries, got %d", len(catalog))
	}
	aliases := map[string]string{}
	for key, pair := range catalog {
		code, name := pair[0], pair[1]
		if old, found := aliases[code]; found && old != name {
			t.Errorf("ambiguous icon alias %s", code)
		}
		aliases[code] = name
		icon := mappedIcon(common.WoxImage{ImageType: "raycast", ImageData: name}, common.WoxImage{})
		if icon.ImageType != common.WoxImageTypeSvg || icon.IsEmpty() {
			t.Errorf("unmapped %s %s", key, name)
			continue
		}
		if name != "raycast.logo" && !strings.Contains(icon.ImageData, "var(--wox-theme-icon-color)") {
			t.Errorf("fixed %s %s", key, name)
		}
		for _, dark := range []bool{false, true} {
			img, err := svg.Render(common.ResolveSVGThemeColor(icon.ImageData, dark, ""), 24, 24)
			if err != nil {
				t.Errorf("%s: %v", key, err)
				break
			}
			visible := false
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 0 {
					visible = true
					break
				}
			}
			if !visible {
				t.Errorf("blank %s", key)
				break
			}
		}
	}
}

// TestIconTint checks the exact swatch pixel and verifies that a per-row
// override never changes the catalog shared by other plugins.
func TestIconTint(t *testing.T) {
	name := "symbol.circle-filled"
	fallback := icons.Get(icons.ActionExecute)
	image := func(value string) common.WoxImage {
		return mappedIcon(common.WoxImage{ImageType: "raycast", ImageData: value}, fallback)
	}
	icon := image(name + "#00ff00")
	img, err := svg.Render(icon.ImageData, 24, 24)
	if err != nil {
		t.Fatal(err)
	}
	if pixel := img.RGBAAt(12, 12); pixel.G != 255 || pixel.R != 0 || pixel.B != 0 || pixel.A != 255 {
		t.Fatalf("incorrect swatch %v", pixel)
	}
	if image("unknown") != fallback || image(name+"#not-a-color") != icons.Get(name) || image(name) == icon {
		t.Fatal("invalid fallback or shared paint")
	}
	if image("raycast.logo#abcdef") != image("raycast.logo") {
		t.Fatal("brand paint changed")
	}
}

// TestAssetTemplate verifies the private suffix never leaks into image loaders.
func TestAssetTemplate(t *testing.T) {
	for _, kind := range []string{"absolute", "url", "base64"} {
		for _, paint := range []string{"#01ff0040", "#invalid"} {
			source := common.WoxImage{ImageType: kind + paint, ImageData: "sample#fragment"}
			got := mappedIcon(source, common.WoxImage{})
			if got.ImageType != kind || got.ImageData != source.ImageData || (paint == "#invalid" && got.TemplateColor != "") || (paint != "#invalid" && got.TemplateColor != paint) {
				t.Fatalf("unexpected asset %+v", got)
			}
		}
	}
}

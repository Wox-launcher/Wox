package extension

import (
	"strings"

	"wox/common"
	"wox/common/icons"
	"wox/plugin/thirdparty/raycast/brand"
)

// The private runtime carries a catalog name and an optional hex suffix.
// Validate before inserting paint in SVG and preserve fixed brand colors.
func mappedIcon(image, fallback common.WoxImage) common.WoxImage {
	if image.IsEmpty() {
		return fallback
	}
	if image.ImageType != "raycast" {
		kind, paint, tinted := strings.Cut(image.ImageType, "#")
		if tinted && (kind == common.WoxImageTypeAbsolutePath || kind == common.WoxImageTypeUrl || kind == common.WoxImageTypeBase64) {
			image.ImageType = kind
			if _, valid := common.ParseThemeColor("#" + paint); valid {
				image.TemplateColor = "#" + paint
			}
		}
		return image
	}
	name, tint, tinted := strings.Cut(image.ImageData, "#")
	if name == "raycast.logo" {
		return brand.Image()
	}
	icon := icons.Get(name)
	if icon.IsEmpty() {
		return fallback
	}
	if tinted && icon.ImageType == common.WoxImageTypeSvg {
		if _, valid := common.ParseThemeColor("#" + tint); valid {
			icon.ImageData = common.ResolveSVGThemeColor(icon.ImageData, false, "#"+tint)
		}
	}
	return icon
}

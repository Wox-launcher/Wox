package launcher

import (
	"testing"
	"wox/ui/contract"
)

// TestSoftwareRenderingSettingNotExposed verifies the removed CPU rendering toggle no longer appears in Settings.
func TestSoftwareRenderingSettingNotExposed(t *testing.T) {
	data, err := settingsDataFromContract(contract.GeneralSettings{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tab := range []string{"appearance", "general"} {
		for _, item := range settingItems(tab, data) {
			if item.key == "UseSoftwareRendering" {
				t.Fatalf("rendering setting must not appear on %s", tab)
			}
		}
	}
}

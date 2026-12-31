package plugin

import (
	"strings"
	"testing"

	"wox/updater"
	"wox/util"
)

func TestWoxVersionCompatibilityInDevelopmentAndProduction(t *testing.T) {
	previous := util.ProdEnv
	t.Cleanup(func() { util.ProdEnv = previous })

	for _, test := range []struct {
		name      string
		prod      string
		minimum   string
		wantError string
	}{
		{name: "development allows future version", minimum: "9999.0.0"},
		{name: "production rejects future version", prod: "true", minimum: "9999.0.0", wantError: "requires Wox 9999.0.0 or later"},
		{name: "development rejects invalid version", minimum: "not-a-version", wantError: "invalid MinWoxVersion"},
		{name: "production rejects invalid version", prod: "true", minimum: "not-a-version", wantError: "invalid MinWoxVersion"},
		{name: "production accepts current version", prod: "true", minimum: updater.CURRENT_VERSION},
		{name: "production accepts default version", prod: "true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			util.ProdEnv = test.prod
			err := ensureWoxVersionSupported("test plugin", test.minimum)
			if test.wantError == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if test.wantError != "" && (err == nil || !strings.Contains(err.Error(), test.wantError)) {
				t.Fatalf("error = %v, want %q", err, test.wantError)
			}
		})
	}

	util.ProdEnv = "true"
	for _, tc := range []struct {
		name    string
		current string
		minimum string
		wantErr bool
	}{
		{name: "older host rejects settings pages", current: "2.5.4", minimum: SettingPageMinWoxVersion, wantErr: true},
		{name: "first supported host accepts settings pages", current: "2.5.5", minimum: SettingPageMinWoxVersion},
		{name: "beta satisfies same base release min version", current: "2.5.2-beta.1", minimum: "2.5.2"},
		{name: "beta satisfies older release min version", current: "2.5.2-beta.1", minimum: "2.5.1"},
		{name: "beta rejects newer release min version", current: "2.5.2-beta.1", minimum: "2.5.3", wantErr: true},
		{name: "beta rejects newer prerelease min version", current: "2.5.2-beta.1", minimum: "2.5.2-beta.2", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureWoxVersionSupportedForCurrent("test plugin", tc.minimum, tc.current)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

package plugin

import (
	"context"
	"net/url"
	"strings"

	"wox/util/browser"
)

type OpenURLOption struct {
	URL string
}

type OpenURLResult struct {
	Success bool
	ErrMsg  string
}

// OpenURL opens an http/https URL in the user's default browser.
func (a *APIImpl) OpenURL(_ context.Context, option OpenURLOption) OpenURLResult {
	if !a.pluginInstance.HasCapability(PluginCapabilityOpenURL) {
		return OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	parsed, err := url.Parse(strings.TrimSpace(option.URL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return OpenURLResult{ErrMsg: "invalid url: only absolute http and https urls are supported"}
	}
	if err := browser.OpenURL(parsed.String(), ""); err != nil {
		return OpenURLResult{ErrMsg: err.Error()}
	}
	return OpenURLResult{Success: true}
}

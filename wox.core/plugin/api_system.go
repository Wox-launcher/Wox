package plugin

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"wox/util/browser"
	"wox/util/shell"
)

type OpenURLOption struct {
	URL string
}

type OpenURLResult struct {
	Success bool
	ErrMsg  string
}

// OpenURL opens an http, https, or mailto URL in the user's default handler.
func (a *APIImpl) OpenURL(ctx context.Context, option OpenURLOption) OpenURLResult {
	if !a.pluginInstance.HasCapability(PluginCapabilityOpenURL) {
		a.Log(ctx, LogLevelWarning, "permission denied: open_url capability not declared")
		return OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	parsed, err := url.Parse(strings.TrimSpace(option.URL))
	if err != nil {
		return OpenURLResult{ErrMsg: "invalid url: only absolute http, https, and mailto urls are supported"}
	}
	scheme := strings.ToLower(parsed.Scheme)
	switch scheme {
	case "http", "https":
		if parsed.Hostname() == "" {
			return OpenURLResult{ErrMsg: "invalid url: only absolute http, https, and mailto urls are supported"}
		}
		if err := browser.OpenURL(parsed.String(), ""); err != nil {
			return OpenURLResult{ErrMsg: err.Error()}
		}
	case "mailto":
		if strings.TrimSpace(parsed.Opaque) == "" {
			return OpenURLResult{ErrMsg: "invalid url: only absolute http, https, and mailto urls are supported"}
		}
		if err := shell.Open(parsed.String()); err != nil {
			return OpenURLResult{ErrMsg: err.Error()}
		}
	default:
		normalized, schemeErr := normalizeCustomURLScheme(scheme)
		if schemeErr != nil {
			return OpenURLResult{ErrMsg: "invalid url: only absolute http, https, mailto, or allowlisted custom scheme urls are supported"}
		}
		if !a.pluginInstance.CanOpenCustomURLScheme(normalized) {
			msg := fmt.Sprintf("permission denied: url scheme %q is not in Permissions.URLSchemes", normalized)
			a.Log(ctx, LogLevelWarning, msg)
			return OpenURLResult{ErrMsg: msg}
		}
		if parsed.Host == "" && strings.TrimSpace(parsed.Opaque) == "" && parsed.Path == "" && parsed.RawQuery == "" {
			return OpenURLResult{ErrMsg: "invalid url: custom scheme url must include a target"}
		}
		if err := shell.Open(parsed.String()); err != nil {
			return OpenURLResult{ErrMsg: err.Error()}
		}
	}
	return OpenURLResult{Success: true}
}

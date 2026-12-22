package system

import (
	"context"
	"net/url"
	"strings"
	"wox/common"
	"wox/network"
	"wox/plugin/system"
)

var prefetchClipboardWebsiteIcons = system.PrefetchWebsiteIcons

// resolveTextRecordIcon uses a cached site favicon for link rows. Queries stay
// local-only; missing icons keep the source app or default text glyph until a
// visible preview fills the cache.
func (c *ClipboardPlugin) resolveTextRecordIcon(ctx context.Context, record ClipboardRecord, normalizedLink string) common.WoxImage {
	icon := c.getDefaultTextIcon()
	if record.IconData != nil && *record.IconData != "" {
		if iconImage, err := common.ParseWoxImage(*record.IconData); err == nil {
			icon = iconImage
		}
	}
	if normalizedLink == "" {
		return icon
	}
	if cached, ok := system.GetWebsiteIconFromCacheOnly(ctx, normalizedLink); ok {
		return cached
	}
	return icon
}

// fetchMissingLinkFavicon looks up the site's icon only when its preview is open.
func (c *ClipboardPlugin) fetchMissingLinkFavicon(ctx context.Context, link string) (common.WoxImage, bool) {
	if ctx.Err() != nil || network.IsOffline() {
		return common.WoxImage{}, false
	}
	if _, cached := system.GetWebsiteIconFromCacheOnly(ctx, link); cached {
		return common.WoxImage{}, false
	}
	host := clipboardLinkHostname(link)
	if host == "" {
		return common.WoxImage{}, false
	}
	if _, attempted := c.faviconFetchAttempted.LoadOrStore(host, true); attempted {
		return common.WoxImage{}, false
	}
	prefetchClipboardWebsiteIcons(ctx, []string{link})
	icon, ok := system.GetWebsiteIconFromCacheOnly(ctx, link)
	if !ok && network.IsOffline() {
		c.faviconFetchAttempted.Delete(host)
	}
	return icon, ok
}

func clipboardLinkHostname(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

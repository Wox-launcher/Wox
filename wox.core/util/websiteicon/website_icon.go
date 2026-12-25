package websiteicon

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/disintegration/imaging"

	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/util"
	"wox/util/imagecache"
)

// FetchEmbedded downloads a direct image or the site favicon and returns bytes that settings can store.
// A cache path is copied into the image so later cache cleanup does not drop the saved icon.
func FetchEmbedded(ctx context.Context, websiteURL string) (common.WoxImage, error) {
	parsed, err := url.Parse(websiteURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return common.WoxImage{}, errors.New("invalid URL")
	}
	if network.IsOffline() && !network.LocalURL(parsed) {
		return common.WoxImage{}, network.ErrOffline
	}
	icon, err := FetchDirectImage(ctx, websiteURL)
	if err == nil {
		return icon, nil
	}
	util.GetLogger().Debug(ctx, "fetch settings icon: direct image failed: "+err.Error())
	if !errors.Is(err, ErrNotAnImage) && IsDirectImageURL(websiteURL) {
		return common.WoxImage{}, err
	}
	icon, err = Fetch(ctx, websiteURL)
	if err != nil {
		return common.WoxImage{}, err
	}
	if icon.IsSVG() {
		source, err := icon.SVGSource()
		if err != nil {
			return common.WoxImage{}, err
		}
		return common.NewWoxImageSvg(source), nil
	}
	if icon.ImageType == common.WoxImageTypeBase64 {
		return icon, nil
	}
	decoded, err := icon.ToImageWithContext(ctx)
	if err != nil {
		return common.WoxImage{}, err
	}
	return common.NewWoxImage(decoded)
}

// Fetch fetches a favicon or reuses the shared on-disk cache.
func Fetch(ctx context.Context, websiteUrl string) (common.WoxImage, error) {
	parseUrl, err := url.Parse(websiteUrl)
	if err != nil {
		return icons.Get(icons.PluginWebsearch), fmt.Errorf("failed to parse url for %s: %s", websiteUrl, err.Error())
	}
	hostUrl := parseUrl.Scheme + "://" + parseUrl.Host

	// check if existed in cache
	iconPathMd5 := fmt.Sprintf("%x", md5.Sum([]byte(hostUrl)))
	basePath := path.Join(util.GetLocation().GetImageCacheDirectory(), "website_icon_"+iconPathMd5)
	iconCachePath := basePath + ".png"
	for _, candidate := range []string{basePath + ".svg", iconCachePath} {
		if info, statErr := os.Stat(candidate); statErr == nil && info.Size() > 0 && !info.IsDir() {
			imagecache.Touch(ctx, candidate, info)
			return common.NewWoxImageAbsolutePath(candidate), nil
		}
	}
	if network.IsOffline() && !network.LocalURL(parseUrl) {
		return icons.Get(icons.PluginWebsearch), network.ErrOffline
	}

	// 1) Try Google favicon service first for public hostnames (usually returns PNG)
	domain := parseUrl.Hostname()
	if domain != "" && !strings.EqualFold(domain, "localhost") && net.ParseIP(domain) == nil {
		googleFaviconUrl := fmt.Sprintf("https://www.google.com/s2/favicons?sz=96&domain_url=%s", url.QueryEscape(domain))
		if downloadErr := util.HttpDownload(ctx, googleFaviconUrl, iconCachePath); downloadErr == nil {
			return common.NewWoxImageAbsolutePath(iconCachePath), nil
		}
	}

	// 2) Fallback to native site HTML + standard path favicon discovery
	img, fetchErr := fetchSiteFavicon(ctx, hostUrl)
	if fetchErr != nil {
		return icons.Get(icons.PluginWebsearch), fmt.Errorf("failed to fetch icons for %s: %s", hostUrl, fetchErr.Error())
	}

	woxImage, woxImageErr := img.embedded()
	if woxImageErr != nil {
		return icons.Get(icons.PluginWebsearch), fmt.Errorf("failed to convert image for %s: %s", hostUrl, woxImageErr.Error())
	}

	// save to cache
	var saveErr error
	if img.svg != "" {
		saveErr = os.WriteFile(basePath+".svg", []byte(img.svg), 0644)
	} else {
		saveErr = imaging.Save(img.raster, iconCachePath)
	}
	if saveErr != nil {
		return woxImage, fmt.Errorf("failed to save image for %s: %s", hostUrl, saveErr.Error())
	}

	return woxImage, nil
}

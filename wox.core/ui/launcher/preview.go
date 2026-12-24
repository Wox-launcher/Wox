package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"wox/plugin"
	"wox/util"
	"wox/util/diagnostic"
)

type previewListData struct {
	Items []previewListItem `json:"items"`
}

type previewListItem struct {
	Icon     *woxImage    `json:"icon"`
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Tails    []resultTail `json:"tails"`
}

// equalContent compares immutable payloads, ignoring the parsed tree derived from PreviewData.
func (p queryPreview) equalContent(other queryPreview) bool {
	return p.PreviewType == other.PreviewType && p.PreviewData == other.PreviewData &&
		p.PreviewOverlayData == other.PreviewOverlayData && p.WoxViewID == other.WoxViewID &&
		p.DefaultHidden == other.DefaultHidden && p.showHiddenFiles == other.showHiddenFiles && p.FallbackText == other.FallbackText &&
		p.ScrollPosition == other.ScrollPosition && slices.Equal(p.PreviewTags, other.PreviewTags) &&
		maps.Equal(p.PreviewProperties, other.PreviewProperties)
}

// previewUnavailable identifies a failed deferred request without interpreting plugin text as a translation key.
const previewUnavailable plugin.WoxPreviewType = "unavailable"

// resolvePreview keeps the local fallback visible until the selected remote preview is ready.
func (a *remotePreviewController) resolvePreview(preview queryPreview) queryPreview {
	if preview.PreviewType != "remote" {
		return normalizePreviewMetadata(preview)
	}
	key := strings.TrimSpace(preview.PreviewData)
	if key == "" {
		return queryPreview{PreviewType: previewUnavailable, PreviewTags: preview.PreviewTags}
	}
	if resolved, ok := a.remotePreviews[key]; ok {
		return normalizePreviewMetadata(resolved)
	}
	if preview.FallbackText != "" {
		preview.PreviewType, preview.PreviewData = "text", preview.FallbackText
	}
	return normalizePreviewMetadata(preview)
}

// prepareRemotePreview starts one deferred preview request before the next render.
func (a *remotePreviewController) prepareRemotePreview(preview queryPreview) {
	if a.isDestroyed() || preview.PreviewType != "remote" {
		return
	}
	key := strings.TrimSpace(preview.PreviewData)
	if key == "" {
		return
	}
	_, loaded := a.remotePreviews[key]
	requested := a.previewRequests[key]
	if !loaded && !requested {
		a.previewRequests[key] = true
		util.Go(a.lifecycleCtx, "load remote preview", func() {
			a.loadRemotePreview(key, preview)
		})
	}
}

func (a *remotePreviewController) loadRemotePreview(path string, fallback queryPreview) {
	if a.isDestroyed() {
		return
	}
	var resolved queryPreview
	parsed, err := url.Parse(path)
	if err != nil || parsed.Path != "/preview" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		err = fmt.Errorf("invalid remote preview path")
	} else {
		ctx, cancel := context.WithTimeout(a.lifecycleCtx, 10*time.Second)
		query := parsed.Query()
		var loaded plugin.WoxPreview
		loaded, err = a.services.ResultPreview(ctx, a.sessionID, query.Get("sessionId"), query.Get("queryId"), query.Get("id"))
		cancel()
		if err == nil {
			resolved = fromCorePreview(loaded)
		}
	}
	if err != nil {
		resolved = queryPreview{PreviewType: previewUnavailable, PreviewTags: fallback.PreviewTags}
		if fallback.FallbackText != "" {
			resolved.PreviewType, resolved.PreviewData = "text", fallback.FallbackText
		}
	}
	if err := a.runOnUI("apply remote preview", func() {
		if a.isDestroyed() {
			return
		}
		if len(a.remotePreviews) >= 256 {
			// Query IDs make these entries short-lived; a bounded reset avoids an LRU on the frame path.
			a.remotePreviews = map[string]queryPreview{}
			a.previewRequests = map[string]bool{path: true}
		}
		a.remotePreviews[path] = resolved
		a.onReady()
	}); err != nil {
		util.GetLogger().Warn(context.Background(), "dispatch remote preview result failed: "+diagnostic.ErrorKind(err))
	}
}

func normalizePreviewMetadata(preview queryPreview) queryPreview {
	if len(preview.PreviewTags) > 0 || len(preview.PreviewProperties) == 0 {
		return preview
	}
	keys := make([]string, 0, len(preview.PreviewProperties))
	for key := range preview.PreviewProperties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	preview.PreviewTags = make([]previewTag, 0, len(keys))
	for _, key := range keys {
		preview.PreviewTags = append(preview.PreviewTags, previewTag{Label: preview.PreviewProperties[key], Tooltip: key})
	}
	return preview
}

func parsePreviewImage(value string) (woxImage, bool) {
	imageType, imageData, ok := strings.Cut(value, ":")
	imageType = strings.TrimSpace(imageType)
	if !ok || imageType == "" || imageData == "" {
		return woxImage{}, false
	}
	return woxImage{ImageType: imageType, ImageData: imageData}, true
}

func decodePreviewList(value string) (previewListData, error) {
	var data previewListData
	if err := json.Unmarshal([]byte(value), &data); err != nil {
		return previewListData{}, err
	}
	return data, nil
}

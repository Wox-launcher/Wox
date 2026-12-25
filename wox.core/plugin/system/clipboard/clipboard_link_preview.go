package system

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"wox/util/diagnostic"

	"wox/common"
	"wox/common/icons"
	"wox/network"
	"wox/plugin"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/imagecache"

	_ "image/gif"
	_ "image/jpeg"

	_ "golang.org/x/image/webp"
	nethtml "golang.org/x/net/html"
)

const (
	clipboardOpenLinkActionID            = "clipboard.open_link"
	clipboardCopyLinkTitleActionID       = "clipboard.copy_link_title"
	clipboardCopyLinkDescriptionActionID = "clipboard.copy_link_description"
	clipboardLinkHTMLLimit               = 256 * 1024
	clipboardLinkImageLimit              = 5 * 1024 * 1024
	clipboardLinkMaxPixels               = 16_000_000
	clipboardLinkMaxRedirects            = 5
	clipboardLinkTitleRunes              = 300
	clipboardLinkDescriptionRunes        = 500
	clipboardLinkFetchTimeout            = 12 * time.Second
	// Sites omit Open Graph tags for non-browser clients, so the preview request
	// identifies itself the same way Wox's shared HTTP client does.
	clipboardLinkUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/132.0.0.0 Safari/537.36"
)

// clipboardLinkFetchSlots caps how many page previews are in flight at once.
// The channel is created on the first fetch, so a disabled or idle clipboard
// plugin does not allocate it.
var (
	clipboardLinkSlotsOnce  sync.Once
	clipboardLinkFetchSlots chan struct{}
)

// clipboardLinkSlots initializes the shared fetch limit on first use.
func clipboardLinkSlots() chan struct{} {
	clipboardLinkSlotsOnce.Do(func() {
		clipboardLinkFetchSlots = make(chan struct{}, 2)
	})
	return clipboardLinkFetchSlots
}

// clipboardLinkCacheDirectory returns the image cache folder that holds link previews.
var clipboardLinkCacheDirectory = func() string {
	return util.GetLocation().GetImageCacheDirectory()
}

// fetchClipboardLinkPreview loads one page. Tests replace it to avoid the network.
var fetchClipboardLinkPreview = fetchClipboardLinkPreviewLive

// clipboardLinkPreview is the cached preview for one normalized URL.
// imagePNG is only set while a fetch is being written out.
type clipboardLinkPreview struct {
	Title       string
	Description string
	ImagePath   string
	DirectImage bool
	imagePNG    []byte
}

type clipboardLinkPreviewCache struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	DirectImage bool   `json:"directImage,omitempty"`
	HasImage    bool   `json:"hasImage,omitempty"`
}

type clipboardLinkMeta struct {
	Title       string
	Description string
	ImageURL    string
}

func (c *ClipboardPlugin) isLinkPreviewEnabled(ctx context.Context) bool {
	return c.api.GetSetting(ctx, clipboardLinkPreviewSettingKey) != "false"
}

// resolveLinkPreview runs on the remote preview worker for the selected row.
func (c *ClipboardPlugin) resolveLinkPreview(ctx context.Context, recordID, raw, normalized string, preview *plugin.WoxPreview) {
	// A row can outlive the setting under which its query was built.
	if ctx.Err() != nil || !c.isLinkPreviewEnabled(ctx) {
		return
	}

	page, ok := c.loadOrFetchLinkPreview(ctx, normalized)
	if !c.isLinkPreviewEnabled(ctx) {
		return
	}
	update := plugin.UpdatableResult{Id: recordID}
	if icon, fetched := c.fetchMissingLinkFavicon(ctx, normalized); fetched {
		update.Icon = &icon
	}
	if !c.isLinkPreviewEnabled(ctx) {
		return
	}
	shown := buildClipboardLinkResultPreview(raw, normalized, page, ok)
	preview.PreviewType, preview.PreviewData, preview.PreviewOverlayData = shown.Type, shown.Data, shown.OverlayData
	if ctx.Err() != nil || (!ok && update.Icon == nil) {
		return
	}
	current := c.api.GetUpdatableResult(ctx, recordID)
	if current == nil {
		return
	}
	if current.SubTitle != nil && *current.SubTitle != shown.SubTitle {
		update.SubTitle = &shown.SubTitle
	}
	if current.Actions != nil && ok {
		actions := c.insertClipboardLinkCopyActions(*current.Actions, shown, recordID)
		if len(actions) != len(*current.Actions) {
			update.Actions = &actions
		}
	}
	if update.Icon != nil || update.SubTitle != nil || update.Actions != nil {
		c.api.UpdateResult(ctx, update)
	}
}

// loadOrFetchLinkPreview coalesces concurrent opens across queries. Only the first
// opener contacts the site, including when a one-time link returns no metadata.
func (c *ClipboardPlugin) loadOrFetchLinkPreview(ctx context.Context, normalized string) (clipboardLinkPreview, bool) {
	if preview, ok := loadClipboardLinkPreview(ctx, normalized); ok {
		return preview, true
	}
	if network.IsOffline() {
		return clipboardLinkPreview{}, false
	}
	done, attempted := c.linkPreviewAttempts.LoadOrStore(normalized, make(chan struct{}))
	if attempted {
		select {
		case <-done:
			return loadClipboardLinkPreview(ctx, normalized)
		case <-ctx.Done():
			return clipboardLinkPreview{}, false
		}
	}
	defer close(done)
	select {
	case clipboardLinkSlots() <- struct{}{}:
		defer func() { <-clipboardLinkSlots() }()
	case <-ctx.Done():
		c.linkPreviewAttempts.Delete(normalized)
		return clipboardLinkPreview{}, false
	}
	if ctx.Err() != nil || !c.isLinkPreviewEnabled(ctx) {
		c.linkPreviewAttempts.Delete(normalized)
		return clipboardLinkPreview{}, false
	}
	fetchCtx, cancel := context.WithTimeout(ctx, clipboardLinkFetchTimeout)
	defer cancel()
	preview, err := fetchClipboardLinkPreview(fetchCtx, normalized)
	if err != nil {
		if errors.Is(err, network.ErrOffline) || network.IsOffline() {
			c.linkPreviewAttempts.Delete(normalized)
		}
		c.api.Log(ctx, plugin.LogLevelInfo, clipboardLinkPreviewLog("skipped", err))
		return clipboardLinkPreview{}, false
	}
	if preview.Title == "" && preview.Description == "" && len(preview.imagePNG) == 0 {
		return clipboardLinkPreview{}, false
	}
	if err := saveClipboardLinkPreview(normalized, &preview); err != nil {
		c.api.Log(ctx, plugin.LogLevelWarning, clipboardLinkPreviewLog("save failed", err))
	}
	preview.imagePNG = nil
	return preview, true
}

// insertClipboardLinkCopyActions uses stable ids because cached action names are translated.
func (c *ClipboardPlugin) insertClipboardLinkCopyActions(actions []plugin.QueryResultAction, shown clipboardLinkResultPreview, recordID string) []plugin.QueryResultAction {
	var extra []plugin.QueryResultAction
	if shown.Title != "" && !clipboardActionsContain(actions, clipboardCopyLinkTitleActionID) {
		extra = append(extra, c.copyLinkTextAction(clipboardCopyLinkTitleActionID, "i18n:plugin_clipboard_copy_link_title", shown.Title))
	}
	if shown.Description != "" && !clipboardActionsContain(actions, clipboardCopyLinkDescriptionActionID) {
		extra = append(extra, c.copyLinkTextAction(clipboardCopyLinkDescriptionActionID, "i18n:plugin_clipboard_copy_link_description", shown.Description))
	}
	if len(extra) == 0 {
		return actions
	}
	insertAt := len(actions)
	for index, action := range actions {
		if action.Id == clipboardOpenLinkActionID {
			insertAt = index + 1
			break
		}
	}
	updated := make([]plugin.QueryResultAction, 0, len(actions)+len(extra))
	updated = append(updated, actions[:insertAt]...)
	updated = append(updated, extra...)
	updated = append(updated, actions[insertAt:]...)
	return updated
}

// clipboardActionsContain identifies an action independently of its display name.
func clipboardActionsContain(actions []plugin.QueryResultAction, id string) bool {
	for _, action := range actions {
		if action.Id == id {
			return true
		}
	}
	return false
}

// clipboardLinkResultPreview is the preview surface for one link row.
type clipboardLinkResultPreview struct {
	Type        string
	Data        string
	OverlayData string
	SubTitle    string
	Title       string
	Description string
}

// buildClipboardLinkResultPreview uses a cached preview when one exists and otherwise
// shows the original clipboard text. Direct image links use the image preview surface.
func buildClipboardLinkResultPreview(rawContent string, normalized string, preview clipboardLinkPreview, ok bool) clipboardLinkResultPreview {
	if !ok {
		return clipboardLinkResultPreview{Type: plugin.WoxPreviewTypeText, Data: rawContent}
	}
	result := clipboardLinkResultPreview{Type: plugin.WoxPreviewTypeMarkdown}
	result.Title = preview.Title
	result.Description = preview.Description
	if preview.Title != "" && preview.Title != strings.TrimSpace(rawContent) && preview.Title != normalized {
		result.SubTitle = preview.Title
	}
	if preview.DirectImage && preview.ImagePath != "" {
		imageValue := common.NewWoxImageAbsolutePath(preview.ImagePath).String()
		result.Type = plugin.WoxPreviewTypeImage
		result.Data = imageValue
		result.OverlayData = imageValue
		return result
	}
	result.Data = formatClipboardLinkPreviewMarkdown(normalized, preview)
	return result
}

// copyLinkTextAction creates a metadata copy action shared by initial and live results.
func (c *ClipboardPlugin) copyLinkTextAction(id string, name string, text string) plugin.QueryResultAction {
	icon := icons.ActionCopyText
	if id == clipboardCopyLinkTitleActionID {
		icon = icons.ActionCopyName
	}
	return plugin.QueryResultAction{
		Id:   id,
		Name: name,
		Icon: icons.Get(icon),
		Action: func(ctx context.Context, _ plugin.ActionContext) {
			if strings.TrimSpace(text) == "" {
				return
			}
			if err := clipboard.WriteText(text); err != nil {
				c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to copy clipboard link text: %s", diagnostic.ErrorKind(err)))
			}
		},
	}
}

// Use the host as a display-only fallback so copying a title still requires real metadata.
func formatClipboardLinkPreviewMarkdown(normalized string, preview clipboardLinkPreview) string {
	parts := make([]string, 0, 3)
	if preview.ImagePath != "" {
		parts = append(parts, clipboardLinkImageMarkdown(preview.ImagePath))
	}
	title := strings.TrimSpace(preview.Title)
	if title == "" {
		if parsed, err := url.Parse(normalized); err == nil {
			title = parsed.Host
		}
	}
	destination := strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(normalized)
	parts = append(parts, "**["+escapeClipboardMarkdownText(title)+"]("+destination+")**")
	if description := strings.TrimSpace(preview.Description); description != "" {
		parts = append(parts, escapeClipboardMarkdownText(description))
	}
	return strings.Join(parts, "\n\n")
}

// clipboardLinkImageMarkdown keeps spaces inside an angle-bracket destination so the
// preview image resolves as a local file instead of another network request.
func clipboardLinkImageMarkdown(imagePath string) string {
	slash := filepath.ToSlash(filepath.Clean(imagePath))
	slash = strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "", "\r", "").Replace(slash)
	return "![](<" + slash + ">)"
}

// escapeClipboardMarkdownText keeps page metadata literal in the Markdown preview.
func escapeClipboardMarkdownText(text string) string {
	flat := strings.Join(strings.Fields(text), " ")
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`", `[`, `\[`, `]`, `\]`).Replace(flat)
}

// loadClipboardLinkPreview reads only local cache files and tolerates independently expired images.
func loadClipboardLinkPreview(ctx context.Context, normalized string) (clipboardLinkPreview, bool) {
	metaPath := clipboardLinkMetaPath(normalized)
	info, err := os.Stat(metaPath)
	if err != nil {
		return clipboardLinkPreview{}, false
	}
	imagecache.Touch(ctx, metaPath, info)
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return clipboardLinkPreview{}, false
	}
	var cached clipboardLinkPreviewCache
	if err := json.Unmarshal(data, &cached); err != nil {
		return clipboardLinkPreview{}, false
	}
	preview := clipboardLinkPreview{Title: cached.Title, Description: cached.Description, DirectImage: cached.DirectImage}
	if cached.HasImage {
		imagePath := clipboardLinkImagePath(normalized)
		imageInfo, statErr := os.Stat(imagePath)
		if statErr != nil {
			preview.DirectImage = false
		} else {
			imagecache.Touch(ctx, imagePath, imageInfo)
			preview.ImagePath = imagePath
		}
	}
	if preview.Title == "" && preview.Description == "" && preview.ImagePath == "" {
		return clipboardLinkPreview{}, false
	}
	return preview, true
}

// saveClipboardLinkPreview writes the image before publishing metadata that references it.
func saveClipboardLinkPreview(normalized string, preview *clipboardLinkPreview) error {
	if preview == nil {
		return fmt.Errorf("missing clipboard link preview")
	}
	dir := clipboardLinkCacheDirectory()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cached := clipboardLinkPreviewCache{Title: preview.Title, Description: preview.Description, DirectImage: preview.DirectImage}
	if len(preview.imagePNG) > 0 {
		imagePath := clipboardLinkImagePath(normalized)
		if err := writeClipboardLinkFile(imagePath, preview.imagePNG); err != nil {
			return err
		}
		preview.ImagePath = imagePath
		cached.HasImage = true
	}
	payload, err := json.Marshal(cached)
	if err != nil {
		return err
	}
	return writeClipboardLinkFile(clipboardLinkMetaPath(normalized), payload)
}

// writeClipboardLinkFile replaces a complete cache file so queries cannot read a partial write.
func writeClipboardLinkFile(dest string, payload []byte) error {
	temp := dest + ".tmp"
	if err := os.WriteFile(temp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, dest)
}

// The wrapped transport error can contain both the copied URL and its hostname.
func clipboardLinkPreviewLog(action string, err error) string {
	return fmt.Sprintf("clipboard link preview %s: error=%s", action, diagnostic.ErrorKind(err))
}

func clipboardLinkCacheKey(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

func clipboardLinkMetaPath(normalized string) string {
	return path.Join(clipboardLinkCacheDirectory(), "clipboard_link_"+clipboardLinkCacheKey(normalized)+".json")
}

func clipboardLinkImagePath(normalized string) string {
	return path.Join(clipboardLinkCacheDirectory(), "clipboard_link_"+clipboardLinkCacheKey(normalized)+".png")
}

// fetchClipboardLinkPreviewLive requests the copied URL with bounded redirects and timeouts.
func fetchClipboardLinkPreviewLive(ctx context.Context, rawURL string) (clipboardLinkPreview, error) {
	normalized := util.NormalizeUrl(strings.TrimSpace(rawURL))
	if err := validateClipboardLinkURL(normalized); err != nil {
		return clipboardLinkPreview{}, err
	}
	client := newClipboardLinkHTTPClient(ctx)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
	if err != nil {
		return clipboardLinkPreview{}, err
	}
	req.Header.Set("User-Agent", clipboardLinkUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,image/webp,image/png,image/jpeg,image/*;q=0.8,*/*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return clipboardLinkPreview{}, err
	}
	finalURL := normalized
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	if err := validateClipboardLinkURL(finalURL); err != nil {
		_ = resp.Body.Close()
		return clipboardLinkPreview{}, err
	}
	return clipboardLinkPreviewFromResponse(ctx, client, finalURL, resp)
}

// clipboardLinkPreviewFromResponse keeps HTML metadata even when its optional image fails.
func clipboardLinkPreviewFromResponse(ctx context.Context, client *http.Client, pageURL string, resp *http.Response) (clipboardLinkPreview, error) {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return clipboardLinkPreview{}, fmt.Errorf("http status %d", resp.StatusCode)
	}
	mediaType := clipboardLinkMediaType(resp.Header.Get("Content-Type"))
	if clipboardLinkResponseIsDirectImage(pageURL, mediaType) {
		data, err := readClipboardLinkLimited(resp.Body, clipboardLinkImageLimit)
		if err != nil {
			return clipboardLinkPreview{}, err
		}
		pngBytes, err := transcodeClipboardLinkImage(data)
		if err != nil {
			return clipboardLinkPreview{}, err
		}
		return clipboardLinkPreview{DirectImage: true, imagePNG: pngBytes}, nil
	}

	data, err := readClipboardLinkLimited(resp.Body, clipboardLinkHTMLLimit)
	if err != nil {
		return clipboardLinkPreview{}, err
	}
	meta := parseClipboardLinkHTML(string(data))
	preview := clipboardLinkPreview{Title: meta.Title, Description: meta.Description}
	imageURL := resolveClipboardLinkReference(pageURL, meta.ImageURL)
	if imageURL == "" {
		return preview, nil
	}
	pngBytes, err := downloadClipboardLinkImage(ctx, client, imageURL)
	if err != nil {
		return preview, nil
	}
	preview.imagePNG = pngBytes
	return preview, nil
}

// clipboardLinkResponseIsDirectImage prefers the response type over a URL's image suffix.
func clipboardLinkResponseIsDirectImage(pageURL string, mediaType string) bool {
	if mediaType == "image/svg+xml" {
		return false
	}
	if strings.HasPrefix(mediaType, "image/") {
		return true
	}
	if strings.HasPrefix(mediaType, "text/") || mediaType == "application/xhtml+xml" || mediaType == "application/xml" || mediaType == "application/json" {
		return false
	}
	return clipboardLinkImageExtension(pageURL) != ""
}

// downloadClipboardLinkImage validates the metadata URL and normalizes a bounded raster image.
func downloadClipboardLinkImage(ctx context.Context, client *http.Client, imageURL string) ([]byte, error) {
	if err := validateClipboardLinkURL(imageURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", clipboardLinkUserAgent)
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/*;q=0.8,*/*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http status %d", resp.StatusCode)
	}
	finalURL := imageURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	if err := validateClipboardLinkURL(finalURL); err != nil {
		return nil, err
	}
	mediaType := clipboardLinkMediaType(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(mediaType, "text/") || mediaType == "image/svg+xml" || mediaType == "application/xhtml+xml" {
		return nil, fmt.Errorf("not an image")
	}
	data, err := readClipboardLinkLimited(resp.Body, clipboardLinkImageLimit)
	if err != nil {
		return nil, err
	}
	return transcodeClipboardLinkImage(data)
}

func readClipboardLinkLimited(reader io.Reader, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(reader, limit))
}

// transcodeClipboardLinkImage checks dimensions before allocating decoded pixels and emits PNG.
func transcodeClipboardLinkImage(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty image")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > clipboardLinkMaxPixels {
		return nil, fmt.Errorf("image dimensions %dx%d are outside the preview limit", config.Width, config.Height)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, decoded); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

// parseClipboardLinkHTML extracts metadata with HTML tokenization so quoted
// delimiters, raw script text, and Unicode cannot corrupt tag boundaries.
func parseClipboardLinkHTML(body string) clipboardLinkMeta {
	var ogTitle, twitterTitle, htmlTitle string
	var ogDescription, twitterDescription, htmlDescription string
	var ogImage, twitterImage string

	tokenizer := nethtml.NewTokenizer(strings.NewReader(body))
	for tokenType := tokenizer.Next(); tokenType != nethtml.ErrorToken; tokenType = tokenizer.Next() {
		if tokenType != nethtml.StartTagToken && tokenType != nethtml.SelfClosingTagToken {
			continue
		}
		token := tokenizer.Token()
		if token.Data == "title" && htmlTitle == "" {
			if tokenizer.Next() == nethtml.TextToken {
				htmlTitle = cleanClipboardLinkText(string(tokenizer.Text()), clipboardLinkTitleRunes)
			}
			continue
		}
		if token.Data != "meta" {
			continue
		}
		var property, name, content string
		for _, attr := range token.Attr {
			switch attr.Key {
			case "property":
				property = attr.Val
			case "name":
				name = attr.Val
			case "content":
				content = attr.Val
			}
		}
		key := strings.ToLower(firstClipboardLinkValue(property, name))
		switch key {
		case "og:title":
			if ogTitle == "" {
				ogTitle = cleanClipboardLinkText(content, clipboardLinkTitleRunes)
			}
		case "og:description":
			if ogDescription == "" {
				ogDescription = cleanClipboardLinkText(content, clipboardLinkDescriptionRunes)
			}
		case "og:image", "og:image:secure_url":
			if ogImage == "" {
				ogImage = strings.TrimSpace(content)
			}
		case "twitter:title":
			if twitterTitle == "" {
				twitterTitle = cleanClipboardLinkText(content, clipboardLinkTitleRunes)
			}
		case "twitter:description":
			if twitterDescription == "" {
				twitterDescription = cleanClipboardLinkText(content, clipboardLinkDescriptionRunes)
			}
		case "twitter:image", "twitter:image:src":
			if twitterImage == "" {
				twitterImage = strings.TrimSpace(content)
			}
		case "description":
			if htmlDescription == "" {
				htmlDescription = cleanClipboardLinkText(content, clipboardLinkDescriptionRunes)
			}
		}
	}

	return clipboardLinkMeta{
		Title:       firstClipboardLinkValue(ogTitle, twitterTitle, htmlTitle),
		Description: firstClipboardLinkValue(ogDescription, twitterDescription, htmlDescription),
		ImageURL:    firstClipboardLinkValue(ogImage, twitterImage),
	}
}

// cleanClipboardLinkText normalizes already-decoded HTML text and caps its display length.
func cleanClipboardLinkText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	value = strings.Join(strings.Fields(value), " ")
	value = strings.ToValidUTF8(value, "")
	if maxRunes > 0 && utf8.RuneCountInString(value) > maxRunes {
		runes := []rune(value)
		value = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return value
}

// firstClipboardLinkValue selects the first non-empty metadata fallback.
func firstClipboardLinkValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// resolveClipboardLinkReference resolves relative metadata images against the final page URL.
func resolveClipboardLinkReference(baseRaw string, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(strings.ToLower(ref), "data:") {
		return ""
	}
	base, err := url.Parse(baseRaw)
	if err != nil {
		return ""
	}
	parsed, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(parsed).String()
}

// clipboardLinkImageExtension recognizes supported raster suffixes when the response type is absent.
func clipboardLinkImageExtension(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return strings.ToLower(path.Ext(parsed.Path))
	default:
		return ""
	}
}

// clipboardLinkMediaType normalizes Content-Type independently of charset or other parameters.
func clipboardLinkMediaType(header string) string {
	mediaType, _, err := mime.ParseMediaType(header)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(header))
	}
	return strings.ToLower(mediaType)
}

// validateClipboardLinkURL accepts the link the user copied, including intranet
// addresses. Only http and https are fetched, and a URL that embeds credentials is skipped.
func validateClipboardLinkURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("unsupported link scheme")
	}
	if parsed.User != nil {
		return fmt.Errorf("link credentials are not fetched")
	}
	if parsed.Hostname() == "" {
		return fmt.Errorf("link host is empty")
	}
	return nil
}

// newClipboardLinkHTTPClient retains Wox's proxy while limiting background request lifetimes.
func newClipboardLinkHTTPClient(ctx context.Context) *http.Client {
	var proxy func(*http.Request) (*url.URL, error)
	base := util.GetHTTPClient(ctx)
	if base != nil {
		if transport, ok := network.BaseTransport(base.Transport).(*http.Transport); ok && transport != nil {
			proxy = transport.Proxy
		}
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy:                 proxy,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		DisableKeepAlives:     true,
	}
	return &http.Client{
		Transport: network.Wrap(transport),
		Timeout:   clipboardLinkFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= clipboardLinkMaxRedirects {
				return fmt.Errorf("stopped after %d redirects", clipboardLinkMaxRedirects)
			}
			return validateClipboardLinkURL(req.URL.String())
		},
	}
}

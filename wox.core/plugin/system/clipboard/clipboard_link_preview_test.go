package system

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"wox/plugin"
	"wox/util"
	"wox/util/clipboard"
)

func TestClipboardLinkURLRejectsUnsupportedTargets(t *testing.T) {
	blocked := []string{
		"example.social",
		"sample.properties",
		"https://user:pass@8.8.8.8/private",
		"file:///C:/Windows/win.ini",
		"javascript:alert(1)",
		"http:///missing-host",
	}
	for _, raw := range blocked {
		if err := validateClipboardLinkURL(raw); err == nil {
			t.Fatalf("validate %s succeeded", raw)
		}
	}

	allowed := []string{
		"https://github.com/org/repo",
		"http://127.0.0.1/secret",
		"http://192.168.1.20/router",
		"http://198.18.0.16/",
		"https://localhost/page",
		"https://8.8.8.8/dns",
	}
	for _, raw := range allowed {
		if err := validateClipboardLinkURL(raw); err != nil {
			t.Fatalf("validate %s: %v", raw, err)
		}
	}
}

func TestParseClipboardLinkHTMLPrefersOpenGraph(t *testing.T) {
	body := `<html><head>
		<title>Ignored</title>
		<meta content="Hello &amp; Wox" property="og:title">
		<meta property="og:description" content="A launcher&#39;s preview">
		<meta property="og:image" content="/cover.png">
		<meta name="twitter:title" content="Tweet">
		<meta name="description" content="Fallback">
	</head></html>`
	meta := parseClipboardLinkHTML(body)
	if meta.Title != "Hello & Wox" || meta.Description != "A launcher's preview" || meta.ImageURL != "/cover.png" {
		t.Fatalf("meta = %+v", meta)
	}
}

func TestParseClipboardLinkHTMLUsesTwitterAndTitleFallback(t *testing.T) {
	body := `<title> Page
		title </title><meta name="twitter:description" content="Shown">`
	meta := parseClipboardLinkHTML(body)
	if meta.Title != "Page title" || meta.Description != "Shown" || meta.ImageURL != "" {
		t.Fatalf("meta = %+v", meta)
	}
}

func TestParseClipboardLinkHTMLHandlesHTMLBoundaries(t *testing.T) {
	cases := []struct {
		name string
		body string
		want clipboardLinkMeta
	}{
		{name: "quoted delimiter", body: `<meta property="og:title" content="A > B">`, want: clipboardLinkMeta{Title: "A > B"}},
		{name: "unicode offsets", body: strings.Repeat("\u0130", 80) + `<title>Hello</title><meta property="og:description" content="World">`, want: clipboardLinkMeta{Title: "Hello", Description: "World"}},
		{name: "comment", body: `<!-- <meta property="og:title" content="Wrong"> --><title>Right</title>`, want: clipboardLinkMeta{Title: "Right"}},
		{name: "script", body: `<script>const tag = '<meta property="og:title" content="Wrong">';</script><title>Right</title>`, want: clipboardLinkMeta{Title: "Right"}},
		{name: "entity decoded once", body: `<meta property="og:title" content="&amp;amp;"><meta property="og:image" content="/image.png?a=1&amp;b=2">`, want: clipboardLinkMeta{Title: "&amp;", ImageURL: "/image.png?a=1&b=2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseClipboardLinkHTML(tc.body); got != tc.want {
				t.Fatalf("metadata = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestClipboardLinkPreviewFromHTMLAndDirectImage(t *testing.T) {
	pngBytes := testClipboardLinkPNG(t)

	var requested []string
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		requested = append(requested, request.URL.String())
		if request.URL.String() != "https://example.com/cover.png" {
			t.Errorf("unexpected image request %s", request.URL)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"image/png"}},
			Body:       io.NopCloser(bytes.NewReader(pngBytes)),
			Request:    request,
		}, nil
	})}

	page := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/html; charset=utf-8"}},
		Body: io.NopCloser(strings.NewReader(
			`<meta property="og:title" content="Wox"><meta property="og:description" content="Search"><meta property="og:image" content="/cover.png">`,
		)),
		Request: newClipboardLinkTestRequest("https://example.com/post"),
	}
	preview, err := clipboardLinkPreviewFromResponse(context.Background(), client, "https://example.com/post", page)
	if err != nil {
		t.Fatalf("preview from html: %v", err)
	}
	if preview.Title != "Wox" || preview.Description != "Search" || preview.DirectImage || len(preview.imagePNG) == 0 {
		t.Fatalf("preview = %+v image=%d", preview, len(preview.imagePNG))
	}
	if len(requested) != 1 {
		t.Fatalf("image requests = %#v", requested)
	}

	direct := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"image/png"}},
		Body:       io.NopCloser(bytes.NewReader(pngBytes)),
		Request:    newClipboardLinkTestRequest("https://example.com/shot.png"),
	}
	imagePreview, err := clipboardLinkPreviewFromResponse(context.Background(), client, "https://example.com/shot.png", direct)
	if err != nil {
		t.Fatalf("direct image: %v", err)
	}
	if !imagePreview.DirectImage || len(imagePreview.imagePNG) == 0 {
		t.Fatalf("direct preview = %+v", imagePreview)
	}
}

func TestClipboardLinkPreviewCacheAndResult(t *testing.T) {
	dir := t.TempDir()
	previousDir := clipboardLinkCacheDirectory
	clipboardLinkCacheDirectory = func() string { return dir }
	t.Cleanup(func() { clipboardLinkCacheDirectory = previousDir })

	normalized := "https://example.com/post"
	raw := "https://example.com/post"
	miss := buildClipboardLinkResultPreview(raw, normalized, clipboardLinkPreview{}, false)
	if miss.Type != plugin.WoxPreviewTypeText || miss.Data != raw || miss.SubTitle != "" {
		t.Fatalf("cache miss = %+v", miss)
	}

	preview := clipboardLinkPreview{
		Title:       "Wox",
		Description: "Search *everything*",
		DirectImage: false,
		imagePNG:    testClipboardLinkPNG(t),
	}
	if err := saveClipboardLinkPreview(normalized, &preview); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, ok := loadClipboardLinkPreview(context.Background(), normalized)
	if !ok || loaded.Title != "Wox" || loaded.Description != preview.Description || loaded.ImagePath == "" || loaded.DirectImage {
		t.Fatalf("loaded = %+v ok=%v", loaded, ok)
	}
	shown := buildClipboardLinkResultPreview(raw, normalized, loaded, true)
	if shown.Type != plugin.WoxPreviewTypeMarkdown || shown.SubTitle != "Wox" || !strings.Contains(shown.Data, "Search \\*everything\\*") {
		t.Fatalf("shown = %+v", shown)
	}
	imageMarkdown := "![](<" + filepath.ToSlash(loaded.ImagePath) + ">)"
	if want := imageMarkdown + "\n\n**[Wox](" + normalized + ")**\n\nSearch \\*everything\\*"; shown.Data != want {
		t.Fatalf("markdown = %q, want %q", shown.Data, want)
	}

	direct := clipboardLinkPreview{DirectImage: true, ImagePath: loaded.ImagePath}
	imageResult := buildClipboardLinkResultPreview("https://example.com/shot.png", "https://example.com/shot.png", direct, true)
	if imageResult.Type != plugin.WoxPreviewTypeImage || !strings.HasPrefix(imageResult.Data, "absolute:") || imageResult.OverlayData != imageResult.Data {
		t.Fatalf("direct result = %+v", imageResult)
	}
}

// The title is the only navigation link, even when page metadata is incomplete.
func TestClipboardLinkPreviewTitle(t *testing.T) {
	const link = "https://example.com/a(b)?periods=180&view=data"
	const destination = "https://example.com/a%28b%29?periods=180&view=data"
	for _, tc := range []struct{ title, label string }{
		{"Open [Data] *2026*", "Open \\[Data\\] \\*2026\\*"},
		{"", "example.com"},
	} {
		shown := buildClipboardLinkResultPreview(link, link, clipboardLinkPreview{Title: tc.title, Description: "Details"}, true)
		want := "**[" + tc.label + "](" + destination + ")**\n\nDetails"
		if shown.Data != want || shown.Title != tc.title {
			t.Fatalf("preview = %+v, want %q with original title %q", shown, want, tc.title)
		}
	}
}

// A bare host may be a filename. Only an explicit web URL can schedule page and icon requests.
func TestClipboardLinkPreviewRequiresExplicitScheme(t *testing.T) {
	initClipboardFaviconCache(t)
	c := &ClipboardPlugin{api: &clipboardFavoritesTestAPI{}}
	kind := string(clipboard.ClipboardTypeText)
	for _, tc := range []struct {
		text    string
		link    bool
		preview bool
	}{
		{"sample.properties", true, false},
		{"example.social", true, false},
		{"example.com:8080/path", true, false},
		{"192.0.2.1", true, false},
		{"report.markdown", false, false},
		{" https://example.social/docs ", true, true},
		{"http://example.corporate/wiki", true, true},
	} {
		if matches := clipboardRecordMatchesType(kind, tc.text, clipboardTypeRefinementLink); matches != tc.link {
			t.Errorf("%q: link filter = %v, want %v", tc.text, matches, tc.link)
		}
		row := c.convertTextRecord(context.Background(), ClipboardRecord{ID: "sample", Type: kind, Content: tc.text}, plugin.Query{})
		if open := clipboardActionsContain(row.Actions, clipboardOpenLinkActionID); open != tc.link {
			t.Errorf("%q: open link action = %v, want %v", tc.text, open, tc.link)
		}
		if load := row.Preview.Load != nil; load != tc.preview {
			t.Errorf("%q: preview loader = %v, want %v", tc.text, load, tc.preview)
		}
	}
}

// Exercise capture, query and the remote callback separately so listing a URL can never consume it.
func TestClipboardLinkFetchesOnlyWhenPreviewIsShown(t *testing.T) {
	initClipboardFaviconCache(t)
	ctx := context.Background()
	link := "https://example.com/new"
	var requested []string
	var iconLookups int
	previousFetch, previousIcons := fetchClipboardLinkPreview, prefetchClipboardWebsiteIcons
	t.Cleanup(func() { fetchClipboardLinkPreview, prefetchClipboardWebsiteIcons = previousFetch, previousIcons })
	fetchClipboardLinkPreview = func(_ context.Context, url string) (clipboardLinkPreview, error) {
		requested = append(requested, url)
		return clipboardLinkPreview{Title: "Visible", Description: "Description"}, nil
	}
	prefetchClipboardWebsiteIcons = func(context.Context, []string) { iconLookups++ }
	api := &clipboardFavoritesTestAPI{settings: map[string]string{isKeepTextHistorySettingKey: "true"}}
	c := &ClipboardPlugin{
		api: api, db: clipboardLinkRecentTestDB{},
		linkPreviewAttempts: util.NewHashMap[string, chan struct{}](), faviconFetchAttempted: util.NewHashMap[string, bool](),
	}
	// Cover both a newly stored URL and repeating the most recent clipboard item.
	c.processClipboardData(ctx, &clipboard.TextData{Text: "https://another.example/unused"})
	c.processClipboardData(ctx, &clipboard.TextData{Text: link})
	query := plugin.Query{Id: "query", SessionId: "session", TriggerKeyword: "cb"}
	response := c.Query(ctx, query)
	c.backgroundTasks.Wait()
	if len(response.Results) != 2 || len(requested) != 0 || iconLookups != 0 {
		t.Fatalf("rows=%d page requests=%v icon lookups=%d", len(response.Results), requested, iconLookups)
	}
	row := response.Results[0]
	if row.Preview.Load == nil || row.Preview.DefaultHidden || row.Preview.PreviewType != plugin.WoxPreviewTypeText || row.Preview.PreviewData != link {
		t.Fatalf("initial preview = %+v", row.Preview)
	}
	api.updatable = &plugin.UpdatableResult{Id: row.Id, SubTitle: &row.SubTitle, Actions: &row.Actions}
	resolved := row.Preview
	scoped := util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	row.Preview.Load(scoped, &resolved)
	if len(requested) != 1 || requested[0] != link || iconLookups != 1 || resolved.PreviewType != plugin.WoxPreviewTypeMarkdown || !strings.Contains(resolved.PreviewData, "Description") {
		t.Fatalf("page requests=%v icon lookups=%d preview=%+v", requested, iconLookups, resolved)
	}
	if len(api.updates) != 1 || api.updates[0].SubTitle == nil || *api.updates[0].SubTitle != "Visible" || api.updates[0].Actions == nil {
		t.Fatalf("updates = %+v", api.updates)
	}
	actions := *api.updates[0].Actions
	index := clipboardResultActionIndex(plugin.QueryResult{Actions: actions}, "i18n:plugin_clipboard_copy_link_title")
	if index < 1 || actions[index-1].Id != clipboardOpenLinkActionID || actions[index].Id != clipboardCopyLinkTitleActionID || row.Restore == nil || row.Restore.Data["recordId"] != row.Id {
		t.Fatalf("metadata action order or identity lost: %+v", actions)
	}
	if util.GetContextQueryId(api.updateCtx) != query.Id || util.GetContextSessionId(api.updateCtx) != query.SessionId {
		t.Fatal("update lost its query scope")
	}
	cached := c.Query(ctx, query).Results[0]
	if cached.Preview.Load != nil || cached.SubTitle != "Visible" || cached.Preview.PreviewData != resolved.PreviewData || resolved.PreviewData != "**[Visible]("+link+")**\n\nDescription" {
		t.Fatalf("cached row = %+v", cached)
	}

	api.settings[clipboardLinkPreviewSettingKey] = "false"
	disabled := c.Query(ctx, query).Results[0]
	if disabled.Preview.Load != nil || disabled.Preview.DefaultHidden || disabled.Preview.PreviewData != link || disabled.SubTitle != "" || clipboardActionsContain(disabled.Actions, clipboardCopyLinkTitleActionID) || !clipboardActionsContain(disabled.Actions, clipboardOpenLinkActionID) {
		t.Fatalf("disabled row = %+v", disabled)
	}
	stale := row.Preview
	row.Preview.Load(scoped, &stale)
	if stale.PreviewType != plugin.WoxPreviewTypeText || stale.PreviewData != link || len(requested) != 1 || iconLookups != 1 || len(api.updates) != 1 {
		t.Fatal("disabled setting allowed a pending callback to load cached content or start a request")
	}
}

// A failed page cannot leave the pane blank or repeatedly consume a single-use URL.
func TestClipboardLinkFailedPreviewKeepsCopiedText(t *testing.T) {
	initClipboardFaviconCache(t)
	ctx := context.Background()
	link := "https://example.com/expired"
	writeClipboardWebsiteIconCache(t, link)
	c := &ClipboardPlugin{api: &clipboardFavoritesTestAPI{}, linkPreviewAttempts: util.NewHashMap[string, chan struct{}]()}
	previousFetch := fetchClipboardLinkPreview
	t.Cleanup(func() { fetchClipboardLinkPreview = previousFetch })
	var requests int
	fetchClipboardLinkPreview = func(context.Context, string) (clipboardLinkPreview, error) {
		requests++
		return clipboardLinkPreview{}, errors.New("page unavailable")
	}

	row := c.convertTextRecord(ctx, ClipboardRecord{ID: "expired", Type: "text", Content: link}, plugin.Query{})
	for i := 0; i < 2; i++ {
		preview := row.Preview
		preview.Load(ctx, &preview)
		if preview.PreviewType != plugin.WoxPreviewTypeText || preview.PreviewData != link || preview.DefaultHidden {
			t.Fatalf("failed preview = %+v", preview)
		}
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

func TestClipboardLinkPreviewLogRedactsQuery(t *testing.T) {
	raw := "https://example.com/reset?token=secret"
	message := clipboardLinkPreviewLog("skipped", &url.Error{Op: "Get", URL: raw, Err: errors.New("dial tcp: connection refused")})
	if strings.Contains(message, "token=secret") || strings.Contains(message, "reset") || strings.Contains(message, "example.com") {
		t.Fatalf("log leaked url: %s", message)
	}
	plain := clipboardLinkPreviewLog("skipped", errors.New("Get \""+raw+"\": timeout"))
	if strings.Contains(plain, "example.com") || strings.Contains(plain, "token=secret") {
		t.Fatalf("log leaked url: %s", plain)
	}
}

func TestClipboardLinkRecordUsesCachedPreview(t *testing.T) {
	dir := t.TempDir()
	previousDir := clipboardLinkCacheDirectory
	clipboardLinkCacheDirectory = func() string { return dir }
	t.Cleanup(func() { clipboardLinkCacheDirectory = previousDir })

	normalized := "https://example.com/record"
	if err := saveClipboardLinkPreview(normalized, &clipboardLinkPreview{
		Title:       "Record title",
		Description: "Record description",
	}); err != nil {
		t.Fatalf("save: %v", err)
	}
	api := &imagePasteFailureAPI{}
	c := &ClipboardPlugin{api: api}
	result := c.convertTextRecord(context.Background(), ClipboardRecord{
		ID:      "record-1",
		Type:    string(clipboard.ClipboardTypeText),
		Content: normalized,
	}, plugin.Query{Env: plugin.QueryEnv{ActiveWindowTitle: "Test window", ActiveWindowPid: 1234}})

	if result.SubTitle != "Record title" || result.Preview.PreviewType != plugin.WoxPreviewTypeMarkdown || !strings.Contains(result.Preview.PreviewData, "Record description") {
		t.Fatalf("result title=%q preview=%+v", result.SubTitle, result.Preview)
	}
	if !clipboardResultHasAction(result, "i18n:plugin_clipboard_copy_link_title") || !clipboardResultHasAction(result, "i18n:plugin_clipboard_copy_link_description") {
		t.Fatalf("missing copy title or description action: %+v", result.Actions)
	}
}

func TestClipboardLinkCopyActionsKeepTranslatedOrderAndIdentity(t *testing.T) {
	c := &ClipboardPlugin{}
	actions := []plugin.QueryResultAction{
		{Id: "copy", Name: "Copy"},
		{Id: clipboardOpenLinkActionID, Name: "打开链接"},
		{Id: "delete", Name: "Delete"},
	}
	shown := clipboardLinkResultPreview{Title: "Page", Description: "Description"}
	updated := c.insertClipboardLinkCopyActions(actions, shown, "row")
	if len(updated) != 5 || updated[2].Id != clipboardCopyLinkTitleActionID || updated[3].Id != clipboardCopyLinkDescriptionActionID {
		t.Fatalf("copy actions are not next to the translated open action: %+v", updated)
	}
	updated[2].Name = "复制标题"
	updated[3].Name = "复制描述"
	if repeated := c.insertClipboardLinkCopyActions(updated, shown, "row"); len(repeated) != len(updated) {
		t.Fatalf("translated actions were duplicated: %+v", repeated)
	}
}

func TestLinkPreviewDeduplicatesConcurrentOpens(t *testing.T) {
	dir := t.TempDir()
	previousDir, previousFetch := clipboardLinkCacheDirectory, fetchClipboardLinkPreview
	clipboardLinkCacheDirectory = func() string { return dir }
	var fetches atomic.Int32
	fetchClipboardLinkPreview = func(_ context.Context, raw string) (clipboardLinkPreview, error) {
		fetches.Add(1)
		return clipboardLinkPreview{Title: raw}, nil
	}
	t.Cleanup(func() {
		clipboardLinkCacheDirectory, fetchClipboardLinkPreview = previousDir, previousFetch
	})
	c := &ClipboardPlugin{api: &clipboardFavoritesTestAPI{}, linkPreviewAttempts: util.NewHashMap[string, chan struct{}]()}
	start := make(chan struct{})
	var producers sync.WaitGroup
	for i := 0; i < 20; i++ {
		producers.Add(1)
		go func(index int) {
			defer producers.Done()
			<-start
			link := "https://example.com/one"
			if index%2 != 0 {
				link = "https://example.com/two"
			}
			if page, ok := c.loadOrFetchLinkPreview(context.Background(), link); !ok || page.Title != link {
				t.Errorf("concurrent open got %+v, want %s", page, link)
			}
		}(i)
	}
	close(start)
	producers.Wait()
	c.backgroundTasks.Wait()
	if fetches.Load() != 2 {
		t.Fatalf("fetches = %d, want one per URL", fetches.Load())
	}
}

type clipboardLinkRecentTestDB struct {
	clipboardQueryTestDB
}

func (clipboardLinkRecentTestDB) GetRecent(context.Context, int, int) ([]ClipboardRecord, error) {
	return []ClipboardRecord{
		{ID: "row", Type: "text", Content: "https://example.com/new", Timestamp: 2},
		{ID: "older", Type: "text", Content: "https://unselected.example/older", Timestamp: 1},
	}, nil
}

func TestClipboardSequentialPasteHasNoPreviewLoader(t *testing.T) {
	c := &ClipboardPlugin{api: &clipboardFavoritesTestAPI{}, db: clipboardLinkRecentTestDB{}}
	response := c.Query(context.Background(), plugin.Query{Id: "paste", SessionId: "session", Command: clipboardPasteCommand})
	if len(response.Results) != 1 || response.Results[0].Preview.Load != nil || !response.Results[0].Preview.IsEmpty() {
		t.Fatalf("sequential paste exposed a preview: %+v", response.Results)
	}
}

// testClipboardLinkPNG encodes a small valid image for cache and HTTP fixtures.
func testClipboardLinkPNG(t *testing.T) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return encoded.Bytes()
}

// newClipboardLinkTestRequest creates the final response URL used by HTTP fixtures.
func newClipboardLinkTestRequest(rawURL string) *http.Request {
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		panic(err)
	}
	return request
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

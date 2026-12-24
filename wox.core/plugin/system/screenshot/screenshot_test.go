package screenshot

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
	"wox/util"
	"wox/util/screenshotedit"
)

type screenshotSceneTestAPI struct {
	plugin.API
	refreshed chan bool
	notified  chan string
}

func (api *screenshotSceneTestAPI) RefreshQuery(_ context.Context, options plugin.RefreshQueryParam) {
	api.refreshed <- options.PreserveSelectedIndex
}

func (api *screenshotSceneTestAPI) Notify(_ context.Context, message string) {
	api.notified <- message
}

func (api *screenshotSceneTestAPI) Log(context.Context, plugin.LogLevel, string) {}

// screenshotCompletionTestUI models clipboard publication before the capture result is available.
type screenshotCompletionTestUI struct {
	common.UI
	clipboardReady    bool
	hideBeforeCapture bool
	result            common.CaptureScreenshotResult
	err               error
}

// CaptureScreenshot separates clipboard readiness from the file-backed result without touching the system clipboard.
func (ui *screenshotCompletionTestUI) CaptureScreenshot(_ context.Context, request common.CaptureScreenshotRequest) (common.CaptureScreenshotResult, error) {
	ui.hideBeforeCapture = request.HideLauncherBeforeCapture
	if ui.clipboardReady {
		request.OnClipboardReady()
	}
	return ui.result, ui.err
}

// TestScreenshotCompletionNotifications checks that successful captures are silent and errors still surface.
func TestScreenshotCompletionNotifications(t *testing.T) {
	for _, test := range []struct {
		name   string
		ready  bool
		result common.CaptureScreenshotResult
		err    error
		want   []string
	}{
		{
			name: "clipboard copied", ready: true,
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusCompleted, ScreenshotPath: "capture.png", ClipboardWriteSucceeded: true},
		},
		{
			name: "history failed", ready: true,
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusFailed, ErrorMessage: "disk full"},
			want:   []string{"i18n:plugin_screenshot_capture_history_save_failed"},
		},
		{
			name: "request failed after publication", ready: true, err: errors.New("disk full"),
			want: []string{"i18n:plugin_screenshot_capture_history_save_failed"},
		},
		{
			name:   "capture failed",
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusFailed, ErrorMessage: "capture failed"},
			want:   []string{"capture failed"},
		},
		{
			name: "capture request failed", err: errors.New("capture unavailable"),
			want: []string{"capture unavailable"},
		},
		{
			name:   "capture failed without details",
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusFailed},
			want:   []string{"i18n:plugin_screenshot_capture_failed"},
		},
		{
			name:   "capture permission denied",
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusFailed, ErrorCode: "permission_denied", ErrorMessage: "native error"},
			want:   []string{"i18n:plugin_screenshot_permission_denied"},
		},
		{
			name:   "file output",
			result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusCompleted, ScreenshotPath: "capture.png"},
		},
		{
			name: "clipboard failed",
			result: common.CaptureScreenshotResult{
				Status: common.CaptureScreenshotStatusCompleted, ScreenshotPath: "capture.png", ClipboardWarningMessage: "busy",
			},
			want: []string{"plugin_screenshot_capture_clipboard_warning"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := &screenshotSceneTestAPI{notified: make(chan string, 4)}
			p := &ScreenshotPlugin{api: api}
			ui := &screenshotCompletionTestUI{clipboardReady: test.ready, result: test.result, err: test.err}
			p.runScreenshotRequest(context.Background(), "", common.DefaultCaptureScreenshotRequest(), ui)
			for _, want := range test.want {
				select {
				case got := <-api.notified:
					if got != want {
						t.Fatalf("got %q want %q", got, want)
					}
				default:
					t.Fatalf("missing notification %q", want)
				}
			}
			select {
			case got := <-api.notified:
				t.Fatalf("unexpected notification %q", got)
			default:
			}
		})
	}
}

func TestScreenshotSceneSaveRunsInBackgroundAndFinishesBeforeUnload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &ScreenshotPlugin{backgroundCtx: ctx, backgroundCancel: cancel}
	started, release, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer cancel()
	returned := make(chan struct{})
	go func() {
		p.saveScreenshotSceneInBackground("capture.jpg", func() error { close(started); <-release; return nil }, nil)
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("capture completion waited for scene encoding")
	}
	<-started
	go func() { p.stopScreenshotBackgroundTasks(); close(stopped) }()
	<-ctx.Done()
	select {
	case <-stopped:
		t.Fatal("unload returned while scene data was still being written")
	default:
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("unload did not finish after scene commit")
	}
}

func TestScreenshotSceneBackgroundCompletionRefreshesOrReportsFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		api := &screenshotSceneTestAPI{refreshed: make(chan bool, 1), notified: make(chan string, 1)}
		p := &ScreenshotPlugin{api: api, backgroundCtx: ctx, backgroundCancel: cancel}
		p.saveScreenshotSceneInBackground("capture.jpg", func() error {
			if fail {
				return errors.New("disk full")
			}
			return nil
		}, nil)
		p.backgroundWG.Wait()
		if fail {
			select {
			case message := <-api.notified:
				if message != "i18n:plugin_screenshot_edit_save_failed" {
					t.Fatal(message)
				}
			default:
				t.Fatal("background scene failure was silent")
			}
		} else {
			select {
			case preserve := <-api.refreshed:
				if !preserve {
					t.Fatal("scene completion reset selection")
				}
			default:
				t.Fatal("ready scene did not refresh edit actions")
			}
		}
		p.stopScreenshotBackgroundTasks()
	}
}

func TestScreenshotHistoryEditActionRequiresScene(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.jpg")
	if err := os.WriteFile(path, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	p := &ScreenshotPlugin{}
	item := screenshotHistoryItem{path: path, fileName: "capture.jpg", size: 5}
	assertEditable := func(want bool) {
		t.Helper()
		result := p.screenshotHistoryResult(item)
		found := false
		for _, action := range result.Actions {
			if action.Name == "i18n:plugin_screenshot_history_edit" {
				found = true
				if action.IsDefault {
					t.Fatal("edit replaced the copy default")
				}
			}
		}
		if found != want {
			t.Fatalf("edit action = %v, want %v", found, want)
		}
	}
	assertEditable(false)
	if err := os.WriteFile(path+screenshotedit.Suffix, []byte("scene"), 0600); err != nil {
		t.Fatal(err)
	}
	assertEditable(true)
	if err := screenshotedit.Remove(path); err != nil {
		t.Fatal(err)
	}
	assertEditable(false)
}

func TestScreenshotHistoryThumbnailHasWidth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preview.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 400, 200))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	if !screenshotHistoryThumbnailHasWidth(path, 400) {
		t.Fatal("matching thumbnail width must remain valid")
	}
	if screenshotHistoryThumbnailHasWidth(path, 1024) {
		t.Fatal("stale thumbnail width must be invalidated")
	}
}

func TestScreenshotHistoryImageExtensions(t *testing.T) {
	for _, path := range []string{"capture.png", "capture.jpg", "capture.JPEG"} {
		if !isScreenshotHistoryImage(path) {
			t.Fatalf("screenshot history rejected %s", path)
		}
	}
	if isScreenshotHistoryImage("capture.webp") {
		t.Fatal("screenshot history accepted an unsupported image")
	}
}

func TestScreenshotHistoryResultDeclaresImage(t *testing.T) {
	item := screenshotHistoryItem{path: "/tmp/capture.png", fileName: "capture.png"}
	result := (&ScreenshotPlugin{}).screenshotHistoryResult(item)
	if len(result.Payloads) != 1 || result.Payloads[0].Type != plugin.ResultPayloadImage || result.Payloads[0].Path != item.path {
		t.Fatalf("unexpected payloads: %#v", result.Payloads)
	}
}

func TestScreenshotAIToolbarSettingIsLastInAIGroup(t *testing.T) {
	settings := (&ScreenshotPlugin{}).GetMetadata().SettingDefinitions
	if len(settings) < 2 {
		t.Fatal("screenshot settings are missing the AI group")
	}
	head, ok := settings[len(settings)-2].Value.(*definition.PluginSettingValueHead)
	if !ok || head.Content != "i18n:plugin_screenshot_ai_head" {
		t.Fatalf("AI group head = %#v", settings[len(settings)-2].Value)
	}
	checkbox, ok := settings[len(settings)-1].Value.(*definition.PluginSettingValueCheckBox)
	if !ok || checkbox.Key != screenshotAIToolbarEnabledSettingKey {
		t.Fatalf("last setting = %#v", settings[len(settings)-1].Value)
	}
	if checkbox.Label != "i18n:plugin_screenshot_ai_toolbar" {
		t.Fatalf("AI toolbar label = %q", checkbox.Label)
	}
}

func TestScreenshotAIToolbarActionsRequiresSettingAndProvider(t *testing.T) {
	actions := screenshotAIToolbarActions(true, true, "Send to AI Chat")
	if len(actions) != 1 || actions[0].ID != screenshotAIExtraActionID || actions[0].Icon != icons.ScreenshotAIChat {
		t.Fatalf("enabled actions = %#v", actions)
	}
	if screenshotAIToolbarActions(false, true, "Send to AI Chat") != nil {
		t.Fatal("disabled setting should hide the AI button")
	}
	if screenshotAIToolbarActions(true, false, "Send to AI Chat") != nil {
		t.Fatal("missing AI provider should hide the AI button")
	}
	if hasConfiguredAIProvider(nil) || hasConfiguredAIProvider([]setting.AIProvider{}) {
		t.Fatal("empty provider list should count as unconfigured")
	}
	if !hasConfiguredAIProvider([]setting.AIProvider{{Name: "openai"}}) {
		t.Fatal("a configured provider should count as available")
	}
}

func TestScreenshotLauncherVisibilityByTrigger(t *testing.T) {
	p := &ScreenshotPlugin{}
	result := p.newScreenshotResult()
	if len(result.Actions) != 1 {
		t.Fatalf("screenshot action count = %d", len(result.Actions))
	}
	if !result.Actions[0].PreventHideAfterAction {
		t.Fatal("finishing an export must not hide a reopened launcher")
	}
	for _, tc := range []struct {
		name     string
		source   common.ShowSource
		editPath string
		wantHide bool
	}{
		{name: "execute launcher result", wantHide: true},
		{name: "silent query hotkey", source: common.ShowSourceQueryHotkey},
		{name: "edit history", editPath: "history.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ui := &screenshotCompletionTestUI{result: common.CaptureScreenshotResult{Status: common.CaptureScreenshotStatusCancelled}}
			ctx := util.WithShowSourceContext(t.Context(), string(tc.source))
			p.runScreenshotRequest(ctx, tc.editPath, common.DefaultCaptureScreenshotRequest(), ui)
			if ui.hideBeforeCapture != tc.wantHide {
				t.Fatalf("hide before capture = %t, want %t", ui.hideBeforeCapture, tc.wantHide)
			}
		})
	}
}

func (api *screenshotSceneTestAPI) ShowToastMsg(ctx context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	api.Notify(ctx, option.Message)
	return plugin.ShowToastMsgResult{Success: true}
}

// History guidance is passive and must never compete with the capture command.
func TestScreenshotEmptyHistory(t *testing.T) {
	p, _, _, _ := newScreenshotStorageTestPlugin(t)
	empty := p.Query(t.Context(), plugin.Query{})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.Title != "i18n:plugin_screenshot_history_empty_title" || empty.EmptyState.SubTitle != "i18n:plugin_screenshot_history_empty_subtitle" {
		t.Fatalf("unexpected history feedback: %+v", empty)
	}
	search := p.Query(t.Context(), plugin.Query{Search: "none"})
	if len(search.Results) != 0 || search.EmptyState != nil {
		t.Fatal("a search should use the default no-match message")
	}
	capture := p.Query(t.Context(), plugin.Query{Command: screenshotCommandNew})
	if len(capture.Results) != 1 || capture.EmptyState != nil {
		t.Fatal("missing capture action")
	}
}

//go:build wox_automation

package automation

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"
	"wox/internal/localipc"

	"wox/i18n"
	"wox/setting"
	"wox/ui/idle"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/processmemory"
	"wox/util/sqlitememory"
)

const (
	automationTokenEnvironment    = "WOX_AUTOMATION_TOKEN"
	automationInfoFileEnvironment = "WOX_AUTOMATION_INFO_FILE"
	maxAutomationRequestBytes     = 1024 * 1024
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rendererDeviceRemovalSimulator interface {
	SimulateAutomationRendererDeviceRemoved() error
}

// Start runs the authenticated automation server for wox_automation builds.
func Start(ctx context.Context, controller Controller) (Info, error) {
	if controller == nil {
		return Info{}, errors.New("automation controller is required")
	}
	token := strings.TrimSpace(os.Getenv(automationTokenEnvironment))
	if token == "" {
		var err error
		token, err = newToken()
		if err != nil {
			return Info{}, err
		}
	}
	listener, err := localipc.ListenPrivate(util.GetLocation().GetWoxDataDirectory())
	if err != nil {
		return Info{}, fmt.Errorf("listen for automation: %w", err)
	}
	info := Info{Address: listener.Addr().String(), Token: token}
	if err := writeInfoFile(info); err != nil {
		_ = listener.Close()
		return Info{}, err
	}

	server := &http.Server{
		Handler:           newHandler(controller, token),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			util.GetLogger().Error(ctx, fmt.Sprintf("Wox automation server stopped: %v", err))
		}
	}()
	return info, nil
}

func newHandler(controller Controller, token string) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			writer.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		provided := strings.TrimSpace(strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer "))
		if len(provided) != len(token) || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, maxAutomationRequestBytes)
		var call rpcRequest
		if err := json.NewDecoder(request.Body).Decode(&call); err != nil {
			writeRPCError(writer, nil, -32700, "invalid JSON-RPC request")
			return
		}
		if call.JSONRPC != "2.0" || call.Method == "" {
			writeRPCError(writer, call.ID, -32600, "invalid JSON-RPC request")
			return
		}
		// UI dispatch can stay blocked after the client times out. Capture stacks
		// from the request cancellation callback, which does not need the UI thread.
		started := time.Now()
		stopDiagnostics := context.AfterFunc(request.Context(), func() {
			stacks := make([]byte, 2*1024*1024)
			n := runtime.Stack(stacks, true)
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("automation request cancelled before completion: method=%s elapsed=%s stackBytes=%d capacity=%d\n%s", call.Method, time.Since(started), n, len(stacks), stacks[:n]))
		})
		defer stopDiagnostics()
		result, rpcErr := dispatch(request.Context(), controller, call.Method, call.Params)
		if rpcErr != nil {
			writeRPCError(writer, call.ID, rpcErr.Code, rpcErr.Message)
			return
		}
		writeRPCResponse(writer, rpcResponse{JSONRPC: "2.0", ID: call.ID, Result: result})
	})
}

// DispatchSurface runs a forwarded UI action without creating another automation listener.
func DispatchSurface(ctx context.Context, controller Controller, method string, params json.RawMessage) (any, error) {
	value, failure := dispatch(ctx, controller, method, params)
	if failure != nil {
		return nil, errors.New(failure.Message)
	}
	return value, nil
}

func dispatch(ctx context.Context, controller Controller, method string, rawParams json.RawMessage) (any, *rpcError) {
	if strings.HasPrefix(method, "semantics.") || strings.HasPrefix(method, "input.") || strings.HasPrefix(method, "render.") || method == "window.hide" || method == "window.capture" || method == "window.bounds" || method == "window.set_bounds" || method == "perf.install_fixture" {
		if forwarder, ok := controller.(interface {
			ForwardAutomation(context.Context, string, json.RawMessage) (any, bool, error)
		}); ok {
			if result, handled, err := forwarder.ForwardAutomation(ctx, method, rawParams); handled {
				return resultOrError(result, err)
			}
		}
	}
	switch method {
	case "i18n.translate":
		var params struct {
			Key string `json:"key"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return i18n.GetI18nManager().TranslateWox(ctx, params.Key), nil
	case "perf.query_state":
		reader, ok := controller.(interface{ AutomationQueryState() (QueryState, error) })
		if !ok {
			return resultOrError(nil, errors.New("query state is unavailable"))
		}
		return resultOrError(reader.AutomationQueryState())
	case "perf.runtime_stats":
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		processBytes, err := processmemory.GetProcessMemoryBytes(os.Getpid())
		if err != nil {
			return resultOrError(nil, err)
		}
		return resultOrError(RuntimeStats{
			PID: os.Getpid(), GOMAXPROCS: runtime.GOMAXPROCS(0), HeapAlloc: stats.HeapAlloc,
			Retained: stats.Sys - stats.HeapReleased, StackInuse: stats.StackInuse, MemProfileRate: runtime.MemProfileRate,
			ProcessMemoryBytes: processBytes,
		}, nil)
	case "perf.idle_monitor":
		view, ok := controller.(interface {
			MeasureIdle(context.Context) (idle.Report, error)
		})
		if !ok {
			return resultOrError(nil, errors.New("idle monitor unavailable"))
		}
		return resultOrError(view.MeasureIdle(ctx))
	case "perf.soak_stats":
		return resultOrError(readSoakStats(controller))
	case "perf.thread_snapshot":
		var params struct {
			Path string `json:"path"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		file, err := os.Create(params.Path)
		if err != nil {
			return resultOrError(nil, err)
		}
		defer file.Close()
		// Goroutine stacks distinguish parked Go workers from native library threads.
		if err := pprof.Lookup("goroutine").WriteTo(file, 2); err != nil {
			return resultOrError(nil, err)
		}
		if err := pprof.Lookup("threadcreate").WriteTo(file, 1); err != nil {
			return resultOrError(nil, err)
		}
		return resultOrError(map[string]any{"pid": os.Getpid(), "sqliteBytes": sqlitememory.UsedBytes(), "databases": sqlitememory.DatabaseStats()}, nil)
	case "perf.sqlite_release":
		before := sqlitememory.UsedBytes()
		sqlitememory.ReleaseIdleMemory(ctx)
		return resultOrError(map[string]any{"before": before, "after": sqlitememory.UsedBytes()}, nil)
	case "perf.native_heap_optimize":
		return resultOrError(nil, processmemory.ReleaseIdleNativeHeap())
	case "perf.memory_snapshot":
		var params struct {
			ProfilePath string `json:"profilePath"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		// Capture the hidden process without showing a diagnostic query, which
		// would recreate the renderer and obscure native resource retention.
		if params.ProfilePath != "" && runtime.MemProfileRate == 0 {
			return resultOrError(nil, errors.New("heap sampling is disabled; restart with GODEBUG=memprofilerate=524288"))
		}
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		pages, err := processmemory.GetPrivateWorkingSetBreakdown(os.Getpid())
		if err != nil {
			return resultOrError(nil, err)
		}
		if params.ProfilePath != "" {
			file, err := os.Create(params.ProfilePath)
			if err != nil {
				return resultOrError(nil, err)
			}
			err = pprof.WriteHeapProfile(file)
			closeErr := file.Close()
			if err != nil {
				return resultOrError(nil, err)
			}
			if closeErr != nil {
				return resultOrError(nil, closeErr)
			}
		}
		return resultOrError(map[string]any{"pid": os.Getpid(), "go": stats, "pages": pages, "goroutines": runtime.NumGoroutine()}, nil)
	case "render.metrics":
		return resultOrError(controller.AutomationFrameMetrics())
	case "render.metrics.reset":
		return resultOrError(true, controller.ResetAutomationFrameMetrics())
	case "render.invalidate":
		return resultOrError(true, controller.RequestAutomationFrame())
	case "render.repaint_debug":
		var params struct {
			Mode woxwidget.RepaintDebugMode `json:"mode"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.SetAutomationRepaintDebugMode(params.Mode))
	case "render.caret_blink":
		var params struct {
			IntervalMs int `json:"intervalMs"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.SetAutomationCaretBlinkInterval(time.Duration(params.IntervalMs)*time.Millisecond))
	case "render.simulate_device_removed":
		simulator, ok := controller.(rendererDeviceRemovalSimulator)
		if !ok {
			return resultOrError(true, errors.New("renderer device removal simulation is unavailable"))
		}
		return resultOrError(true, simulator.SimulateAutomationRendererDeviceRemoved())
	case "perf.install_fixture":
		var params struct {
			Name string `json:"name"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(params.Name) == "" {
			return nil, invalidParams(errors.New("fixture name is required"))
		}
		installer, ok := controller.(interface {
			InstallAutomationPerfFixture(string) error
		})
		if !ok {
			return resultOrError(true, errors.New("perf fixture installation is unavailable"))
		}
		return resultOrError(true, installer.InstallAutomationPerfFixture(params.Name))
	case "semantics.snapshot":
		return controller.AutomationSnapshot(), nil
	case "semantics.wait":
		var params struct {
			AfterGeneration uint64 `json:"afterGeneration"`
			TimeoutMS       int    `json:"timeoutMs"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if params.TimeoutMS <= 0 || params.TimeoutMS > 30000 {
			params.TimeoutMS = 5000
		}
		waitCtx, cancel := context.WithTimeout(ctx, time.Duration(params.TimeoutMS)*time.Millisecond)
		defer cancel()
		snapshot, err := controller.WaitForAutomationChange(waitCtx, params.AfterGeneration)
		return resultOrError(snapshot, err)
	case "semantics.perform":
		var params struct {
			AutomationID string                    `json:"automationId"`
			Action       woxui.AccessibilityAction `json:"action"`
			Value        string                    `json:"value"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if params.AutomationID == "" || params.Action == "" {
			return nil, invalidParams(errors.New("automationId and action are required"))
		}
		return resultOrError(true, controller.PerformAutomationAction(params.AutomationID, params.Action, params.Value))
	case "input.key":
		var params struct {
			Key       woxui.Key          `json:"key"`
			Modifiers woxui.KeyModifiers `json:"modifiers"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if params.Key == "" {
			return nil, invalidParams(errors.New("key is required"))
		}
		return resultOrError(controller.PressAutomationKey(params.Key, params.Modifiers))
	case "input.key_event":
		var params struct {
			Key       woxui.Key          `json:"key"`
			Modifiers woxui.KeyModifiers `json:"modifiers"`
			Down      bool               `json:"down"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if params.Key == "" {
			return nil, invalidParams(errors.New("key is required"))
		}
		return resultOrError(controller.DispatchAutomationKey(woxui.KeyEvent{Key: params.Key, Modifiers: params.Modifiers, Down: params.Down}))
	case "input.pointer":
		var event woxui.PointerEvent
		if err := decodeParams(rawParams, &event); err != nil {
			return nil, invalidParams(err)
		}
		if event.Kind > woxui.PointerScroll {
			return nil, invalidParams(errors.New("unsupported pointer event kind"))
		}
		if event.Button > woxui.PointerButtonMiddle {
			return nil, invalidParams(errors.New("unsupported pointer button"))
		}
		return resultOrError(true, controller.DispatchAutomationPointer(event))
	case "input.text":
		var params struct {
			Text string `json:"text"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.EnterAutomationText(params.Text))
	case "suite.reset":
		return resultOrError(true, controller.ResetAutomationState())
	case "window.show":
		return resultOrError(true, controller.ShowAutomationWindow())
	case "window.open_selection_query":
		var params struct {
			Text string `json:"text"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(params.Text) == "" {
			return nil, invalidParams(errors.New("selection text is required"))
		}
		return resultOrError(true, controller.OpenAutomationSelectionQuery(params.Text))
	case "window.open_file_selection_query":
		var params struct {
			Paths []string `json:"paths"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if len(params.Paths) == 0 {
			return nil, invalidParams(errors.New("selection paths are required"))
		}
		provider, ok := controller.(interface{ OpenAutomationFileSelectionQuery([]string) error })
		if !ok {
			return resultOrError(false, errors.New("file selection query automation is unavailable"))
		}
		return resultOrError(true, provider.OpenAutomationFileSelectionQuery(params.Paths))
	case "window.open_quickjump_query":
		var params struct {
			Query string `json:"query"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.OpenAutomationQuickJumpQuery(params.Query))
	case "window.upsert_query_hotkey":
		var entry setting.QueryHotkey
		if err := decodeParams(rawParams, &entry); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(entry.Hotkey) == "" {
			return nil, invalidParams(errors.New("hotkey is required"))
		}
		provider, ok := controller.(interface {
			UpsertAutomationQueryHotkey(setting.QueryHotkey) error
		})
		if !ok {
			return resultOrError(false, errors.New("query hotkey upsert automation is unavailable"))
		}
		return resultOrError(true, provider.UpsertAutomationQueryHotkey(entry))
	case "window.trigger_query_hotkey":
		var params struct {
			Hotkey string `json:"hotkey"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(params.Hotkey) == "" {
			return nil, invalidParams(errors.New("hotkey is required"))
		}
		provider, ok := controller.(interface{ TriggerAutomationQueryHotkey(string) error })
		if !ok {
			return resultOrError(false, errors.New("query hotkey trigger automation is unavailable"))
		}
		return resultOrError(true, provider.TriggerAutomationQueryHotkey(params.Hotkey))
	case "window.focus_instance":
		var params struct {
			InstanceName string `json:"instanceName"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.SetAutomationFocusInstance(params.InstanceName))
	case "window.open_settings":
		var params struct {
			Path string `json:"path"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		return resultOrError(true, controller.OpenAutomationSettings(params.Path))
	case "window.hide":
		return resultOrError(true, controller.HideAutomationWindow())
	case "window.state":
		var params struct {
			InstanceName string `json:"instanceName"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(params.InstanceName) == "" {
			return nil, invalidParams(errors.New("instanceName is required"))
		}
		state, err := controller.AutomationWindowState(params.InstanceName)
		return resultOrError(state, err)
	case "window.bounds":
		bounds, err := controller.AutomationWindowBounds()
		return resultOrError(bounds, err)
	case "window.set_bounds":
		var bounds woxui.Rect
		if err := decodeParams(rawParams, &bounds); err != nil {
			return nil, invalidParams(err)
		}
		if bounds.Width <= 0 || bounds.Height <= 0 {
			return nil, invalidParams(errors.New("window bounds must have a positive size"))
		}
		return resultOrError(true, controller.SetAutomationWindowBounds(bounds))
	case "window.capture":
		var params struct {
			Path string `json:"path"`
		}
		if err := decodeParams(rawParams, &params); err != nil {
			return nil, invalidParams(err)
		}
		if strings.TrimSpace(params.Path) == "" {
			return nil, invalidParams(errors.New("capture path is required"))
		}
		return resultOrError(true, controller.CaptureAutomationWindow(params.Path))
	default:
		return nil, &rpcError{Code: -32601, Message: "method not found"}
	}
}

func decodeParams(raw json.RawMessage, target any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	return json.Unmarshal(raw, target)
}

func invalidParams(err error) *rpcError {
	return &rpcError{Code: -32602, Message: err.Error()}
}

func resultOrError(result any, err error) (any, *rpcError) {
	if err != nil {
		return nil, &rpcError{Code: -32000, Message: err.Error()}
	}
	return result, nil
}

func writeRPCError(writer http.ResponseWriter, id json.RawMessage, code int, message string) {
	writeRPCResponse(writer, rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message}})
}

func writeRPCResponse(writer http.ResponseWriter, response rpcResponse) {
	writer.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(writer).Encode(response); err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	}
}

func newToken() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate automation token: %w", err)
	}
	return hex.EncodeToString(value), nil
}

func writeInfoFile(info Info) error {
	path := strings.TrimSpace(os.Getenv(automationInfoFileEnvironment))
	if path == "" {
		return nil
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary automation info file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write temporary automation info file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary automation info file: %w", err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("publish automation info file: %w", err)
	}
	return nil
}

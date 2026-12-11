package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"wox/network"
	"wox/plugin"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/processmemory"
	"wox/util/shell"

	"github.com/google/uuid"
	"github.com/tidwall/gjson"
)

type WebsocketHost struct {
	owner          atomic.Pointer[plugin.Instance]
	claimed        atomic.Bool
	ws             *util.WebsocketClient
	host           plugin.Host
	requestMap     *util.HashMap[string, chan JsonRpcResponse]
	hostProcess    *hostProcess
	statusLock     sync.RWMutex
	lifecycle      sync.Mutex
	offlineRelease func()
	// Opaque tokens bind nested tool RPCs to a live parent on this host and plugin.
	pluginToolCalls sync.Map

	// Runtime status needs the exact executable and startup error. The previous
	// IsStarted-only state collapsed missing interpreters, process launch
	// failures, and websocket connection failures into the same stopped state.
	executablePath string
	lastStartError string
	startFailure   plugin.RuntimeHostStartFailure
}

func (w *WebsocketHost) getHostName(ctx context.Context) string {
	return fmt.Sprintf("%s Host Impl", w.host.GetRuntime(ctx))
}

func (w *WebsocketHost) StartHost(ctx context.Context, executablePath string, entry string, envs []string, executableArgs ...string) error {
	w.lifecycle.Lock()
	defer w.lifecycle.Unlock()
	if w.IsHostStarted(ctx) {
		return nil
	}
	if w.offlineRelease != nil {
		w.offlineRelease()
		w.offlineRelease = nil
	}
	callerCtx := ctx
	ctx, release, policyErr := network.Default.Begin(context.WithoutCancel(ctx))
	if policyErr != nil {
		return policyErr
	}
	started := false
	defer func() {
		if !started {
			release()
		}
	}()
	w.setStartState(executablePath, "", "")

	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		startErr := fmt.Errorf("failed to generate host authentication secret: %w", err)
		return w.recordStartFailure(ctx, executablePath, plugin.RuntimeHostStartPrepare, startErr)
	}
	secret := hex.EncodeToString(secretBytes)
	envs = append(envs, "WOX_HOST_SECRET="+secret)

	port, portErr := util.GetAvailableTcpPort(ctx)
	if portErr != nil {
		startErr := fmt.Errorf("failed to get available port: %w", portErr)
		return w.recordStartFailure(ctx, executablePath, plugin.RuntimeHostStartPrepare, startErr)
	}

	util.GetLogger().Info(ctx, fmt.Sprintf("<%s> starting host on port %d", w.getHostName(ctx), port))
	util.GetLogger().Debug(ctx, fmt.Sprintf("<%s> host pathKind: %s", w.getHostName(ctx), diagnostic.PathKind(executablePath)))
	util.GetLogger().Debug(ctx, fmt.Sprintf("<%s> host entry location: %s", w.getHostName(ctx), diagnostic.PathKind(entry)))
	util.GetLogger().Info(ctx, fmt.Sprintf("<%s> host argument count: %d", w.getHostName(ctx), len(executableArgs)))
	util.GetLogger().Debug(ctx, fmt.Sprintf("<%s> host log directoryKind: %s", w.getHostName(ctx), diagnostic.PathKind(util.GetLocation().GetLogHostsDirectory())))
	util.GetLogger().Info(ctx, fmt.Sprintf("<%s> wox pid: %d", w.getHostName(ctx), os.Getpid()))

	var args []string
	args = append(args, executableArgs...)
	args = append(args, entry, fmt.Sprintf("%d", port), util.GetLocation().GetLogHostsDirectory(), fmt.Sprintf("%d", os.Getpid()))

	stderr := &hostStderr{}
	cmd := shell.BuildCommand(executablePath, envs, args...)
	if filepath.IsAbs(executablePath) {
		cmd.Dir = filepath.Dir(executablePath)
	}
	cmd.Stdout = util.GetLogger().ExternalOutputWriter()
	cmd.Stderr = io.MultiWriter(cmd.Stdout, stderr)
	group, err := startHostGroup(cmd)
	if err != nil {
		startErr := fmt.Errorf("failed to start host process with %s: %w", executablePath, err)
		return w.recordStartFailure(ctx, executablePath, plugin.RuntimeHostStartSpawn, startErr)
	}
	hostCtx, cancelHost := context.WithCancelCause(ctx)
	process := watchHostProcess(cmd, stderr, group, cancelHost)
	stopOffline := context.AfterFunc(ctx, process.stop)
	defer func() {
		if !started {
			stopOffline()
		}
	}()
	// Caller cancellation applies to connection setup, while the established host stays under offline policy.
	stopStartup := context.AfterFunc(callerCtx, func() { cancelHost(callerCtx.Err()) })
	connectErr := w.startWebsocketServer(hostCtx, port, secret)
	if !stopStartup() && connectErr == nil {
		connectErr = callerCtx.Err()
	}
	if connectErr != nil {
		// Snapshot the cause before terminating an otherwise live host on connection timeout.
		stage := plugin.RuntimeHostStartConnect
		startErr := fmt.Errorf("host process started but websocket connection failed: %w", connectErr)
		select {
		case <-process.done:
			stage = plugin.RuntimeHostStartEarlyExit
			startErr = process.exitError()
			util.GetLogger().Info(ctx, fmt.Sprintf("<%s> host exited before connection: exitCode=%d", w.getHostName(ctx), process.cmd.ProcessState.ExitCode()))
		default:
			if detail := stderr.detail(); detail != "" {
				startErr = fmt.Errorf("%w: %s", startErr, detail)
			}
		}
		cancelHost(startErr)
		if client := w.websocketClient(); client != nil {
			client.Close(ctx)
		}
		w.terminateHostProcess(ctx, process)
		return w.recordStartFailure(ctx, executablePath, stage, startErr)
	}

	w.statusLock.Lock()
	w.claimed.Store(false)
	w.owner.Store(nil)
	w.hostProcess = process
	started = true
	w.offlineRelease = func() { stopOffline(); release() }
	w.statusLock.Unlock()
	w.setStartState(executablePath, "", "")
	return nil
}

func (w *WebsocketHost) StopHost(ctx context.Context) {
	w.lifecycle.Lock()
	defer w.lifecycle.Unlock()
	if w.offlineRelease != nil {
		w.offlineRelease()
		w.offlineRelease = nil
	}
	util.GetLogger().Info(ctx, fmt.Sprintf("<%s> stopping host", w.getHostName(ctx)))
	// Detach state before closing it because in-flight RPCs may observe this host.
	w.statusLock.Lock()
	client := w.ws
	w.ws = nil
	hostProcess := w.hostProcess
	w.hostProcess = nil
	w.statusLock.Unlock()
	if client != nil {
		client.Close(ctx)
	}
	if hostProcess != nil {
		w.terminateHostProcess(ctx, hostProcess)
	}
}

// ProcessID returns the active shared runtime host PID for release diagnostics.
func (w *WebsocketHost) ProcessID() int {
	w.statusLock.RLock()
	defer w.statusLock.RUnlock()
	if w.hostProcess == nil {
		return 0
	}
	select {
	case <-w.hostProcess.done:
		return 0
	default:
		return w.hostProcess.cmd.Process.Pid
	}
}

// terminateHostProcess kills a host and waits for Windows to release its file handles.
func (w *WebsocketHost) terminateHostProcess(ctx context.Context, process *hostProcess) {
	if process == nil {
		return
	}

	select {
	case <-process.done:
		return
	default:
	}
	pid := process.cmd.Process.Pid
	// Kill the host tree, not only the host. A Python plugin that shells out to uv leaves
	// uv.exe behind if we only TerminateProcess the interpreter.
	process.stop()
	util.GetLogger().Info(ctx, fmt.Sprintf("<%s> killed host process tree(%d)", w.getHostName(ctx), pid))

	<-process.done
}

func (w *WebsocketHost) IsHostStarted(ctx context.Context) bool {
	client := w.websocketClient()
	return client != nil && client.IsConnected()
}

// websocketClient snapshots the connection while mode switches can detach it.
func (w *WebsocketHost) websocketClient() *util.WebsocketClient {
	w.statusLock.RLock()
	defer w.statusLock.RUnlock()
	return w.ws
}

func (w *WebsocketHost) GetExecutablePath() string {
	w.statusLock.RLock()
	defer w.statusLock.RUnlock()

	return w.executablePath
}

func (w *WebsocketHost) GetLastStartError() string {
	detail, _ := w.lastStartFailure()
	return detail
}

func (w *WebsocketHost) lastStartFailure() (string, plugin.RuntimeHostStartFailure) {
	w.statusLock.RLock()
	defer w.statusLock.RUnlock()

	return w.lastStartError, w.startFailure
}

// recordStartFailure keeps detailed stderr in the local runtime card and a bounded reason in diagnostics.
func (w *WebsocketHost) recordStartFailure(ctx context.Context, path string, stage plugin.RuntimeHostStartFailure, err error) error {
	w.setStartState(path, err.Error(), stage)
	util.GetLogger().Warn(ctx, fmt.Sprintf("<%s> host startup failed: stage=%s", w.getHostName(ctx), stage))
	return err
}

func (w *WebsocketHost) setStartState(executablePath, lastStartError string, stage plugin.RuntimeHostStartFailure) {
	w.statusLock.Lock()
	defer w.statusLock.Unlock()

	w.executablePath = executablePath
	w.lastStartError = lastStartError
	w.startFailure = stage
}

func (w *WebsocketHost) LoadPlugin(ctx context.Context, metadata plugin.Metadata, pluginDirectory string) (plugin.Plugin, error) {
	if !w.claimed.CompareAndSwap(false, true) {
		return nil, fmt.Errorf("host already assigned a plugin")
	}
	w.owner.Store(plugin.GetPluginManager().GetPluginInstanceById(metadata.Id))
	util.GetLogger().Info(ctx, fmt.Sprintf("start loading plugin, directoryKind: %s", diagnostic.PathKind(pluginDirectory)))
	_, loadPluginErr := w.invokeMethod(ctx, metadata, "loadPlugin", map[string]string{
		"PluginId":        metadata.Id,
		"PluginDirectory": pluginDirectory,
		"Entry":           metadata.Entry,
		"EntryMode":       plugin.PluginEntryMode(metadata),
	})
	if loadPluginErr != nil {
		return nil, loadPluginErr
	}

	return NewWebsocketPlugin(metadata, w), nil
}

func (w *WebsocketHost) UnloadPlugin(ctx context.Context, metadata plugin.Metadata) {
	_, unloadPluginErr := w.invokeMethod(ctx, metadata, "unloadPlugin", map[string]string{
		"PluginId": metadata.Id,
	})
	if unloadPluginErr != nil {
		util.GetLogger().Error(ctx, fmt.Sprintf("failed to unload plugin: %s", diagnostic.ErrorKind(unloadPluginErr)))
	}
}

func (w *WebsocketHost) invokeMethod(ctx context.Context, metadata plugin.Metadata, method string, params map[string]string) (result any, err error) {
	// Releasing host-owned callbacks is local housekeeping and never invokes plugin
	// code. It must still run while offline mode blocks ordinary plugin calls.
	if method != "ping" && !(method == "windowEvent" && params["Release"] == "true") && !(method == "woxviewPreviewEvent" && params["Lifecycle"] == "true") && method != "releaseQueryResults" && method != "releasePluginPreview" && method != "retireToolbarSnapshot" && !(method == "toastMsgAction" && params["Invoke"] == "false") {
		var release func()
		ctx, release, err = network.Default.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
	}
	client := w.websocketClient()
	if client == nil || !client.IsConnected() {
		return "", fmt.Errorf("host is not connected")
	}

	w.statusLock.RLock()
	var processDone <-chan struct{}
	if w.hostProcess != nil {
		processDone = w.hostProcess.done
	}
	w.statusLock.RUnlock()
	var completion chan JsonRpcResponse
	var completionID string
	var releaseTask func()
	if owner := w.owner.Load(); owner != nil {
		detached := method == "action" || method == "formAction" || method == "hotkeyEvent" || method == "toolbarMsgAction" || method == "onDeepLink"
		// Widget actions can start a task that outlives the card's refresh. Snapshot reads stay passive.
		interactive := detached || method == "query" || method == "runWidgetAction" || method == "onInvokePluginTool" || method == "onExecuteResultAction" || method == "onSubmitResultActionForm" ||
			(method == "windowEvent" && params["Release"] != "true") || (method == "toastMsgAction" && params["Invoke"] == "true") || (method == "woxviewPreviewEvent" && params["Lifecycle"] != "true")
		if interactive {
			releaseTask = owner.TrackUserTask()
			if releaseTask == nil {
				return nil, fmt.Errorf("plugin process is stopping")
			}
			if detached && processDone != nil {
				// Dispatch has its normal RPC deadline. Completion stays tied to this interpreter.
				completionID = uuid.NewString()
				completion = make(chan JsonRpcResponse, 1)
				w.requestMap.Store(completionID, completion)
				params = maps.Clone(params)
				if params == nil {
					params = map[string]string{}
				}
				params["TaskCompletionId"] = completionID
			}
			defer func() {
				if releaseTask != nil {
					releaseTask()
					if completion != nil {
						w.requestMap.Delete(completionID)
					}
				}
			}()
		}
	}
	request := JsonRpcRequest{
		SessionId:  util.GetContextSessionId(ctx),
		QueryId:    util.GetContextQueryId(ctx),
		TraceId:    util.GetContextTraceId(ctx),
		Id:         uuid.NewString(),
		PluginId:   metadata.Id,
		PluginName: metadata.GetName(ctx),
		Method:     method,
		Type:       JsonRpcTypeRequest,
		Params:     params,
	}
	if method == "query" || method == "onMRURestore" || method == "restoreQueryResult" {
		if register, managed := plugin.QueryResultLifetime(ctx); managed {
			request.ManagedQuery = true
			sessionID, queryID := request.SessionId, request.QueryId
			// Register only after this RPC exits: even canceled/failed queries have
			// already been sent before their cleanup can be sent on this connection.
			defer register(w, func() {
				util.Go(util.NewTraceContext(), "release host query callbacks", func() {
					// A restarted host owns fresh caches; never send an old release to it.
					if w.websocketClient() != client {
						return
					}
					releaseCtx := util.WithQueryIdContext(util.WithSessionContext(util.NewTraceContext(), sessionID), queryID)
					if _, err := w.invokeMethod(releaseCtx, metadata, "releaseQueryResults", nil); err != nil {
						util.GetLogger().Debug(releaseCtx, "failed to release host query callbacks: "+diagnostic.ErrorKind(err))
					}
				})
			})
		}
	}
	util.GetLogger().Debug(ctx, fmt.Sprintf("<Wox -> %s> invoke plugin method: %s, request id: %s", w.getHostName(ctx), method, request.Id))

	jsonData, marshalErr := json.Marshal(request)
	if marshalErr != nil {
		return "", marshalErr
	}

	// Buffer the response so a cancellation racing with delivery cannot strand
	// the websocket reader after the caller removes this request from the map.
	resultChan := make(chan JsonRpcResponse, 1)
	w.requestMap.Store(request.Id, resultChan)
	defer w.requestMap.Delete(request.Id)

	startTimestamp := util.GetSystemTimestamp()
	disconnected, sendErr := client.SendWithLifetime(ctx, jsonData)
	if sendErr != nil {
		return "", sendErr
	}

	select {
	case <-ctx.Done():
		if method == "query" {
			notification := request
			notification.Id = uuid.NewString()
			notification.Method = "cancelQuery"
			notification.Params = map[string]string{"RequestId": request.Id}
			if data, err := json.Marshal(notification); err == nil {
				util.Go(ctx, "cancel host query", func() {
					notifyCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 50*time.Millisecond)
					defer cancel()
					_ = client.Send(notifyCtx, data)
				})
			}
		}
		return "", fmt.Errorf("request canceled, request id: %s: %w", request.Id, context.Cause(ctx))
	case <-disconnected:
		return nil, fmt.Errorf("host disconnected during %s", method)
	case <-processDone:
		return nil, fmt.Errorf("plugin host exited during %s", method)
	case response := <-resultChan:
		util.GetLogger().Debug(ctx, fmt.Sprintf("invoke plugin method: %s finished, response time: %dms", method, util.GetSystemTimestamp()-startTimestamp))
		if response.Error != "" {
			return "", errors.New(response.Error)
		}
		// Only acknowledged dispatches outlive the RPC deadline. A lost transport
		// invalidates every completion promised on that socket, even after reconnect.
		if completion != nil {
			done := releaseTask
			releaseTask = nil
			util.Go(ctx, "wait for plugin callback completion", func() {
				defer done()
				defer w.requestMap.Delete(completionID)
				select {
				case <-disconnected:
				case <-processDone:
				case <-completion:
				}
			})
		}

		return response.Result, nil
	}
}

// ping checks the runtime event loop independently of loaded plugin code.
func (w *WebsocketHost) ping(ctx context.Context) error {
	_, err := w.invokeMethod(ctx, plugin.Metadata{}, "ping", nil)
	return err
}

func (w *WebsocketHost) decodeHostResult(result any, target any) error {
	if result == nil {
		return fmt.Errorf("result is nil")
	}

	var raw []byte
	switch typed := result.(type) {
	case string:
		raw = []byte(typed)
	default:
		marshalResult, marshalErr := json.Marshal(typed)
		if marshalErr != nil {
			return fmt.Errorf("failed to marshal host result: %w", marshalErr)
		}
		raw = marshalResult
	}

	if err := json.Unmarshal(raw, target); err != nil {
		return fmt.Errorf("failed to unmarshal host result: %w", err)
	}

	return nil
}

func (w *WebsocketHost) startWebsocketServer(ctx context.Context, port int, secret string) error {
	client := util.NewWebsocketClientWithHandshake(fmt.Sprintf("ws://127.0.0.1:%d", port), http.Header{"X-Wox-Host-Secret": {secret}}, http.Header{"X-Wox-Host-Protocol": {"1"}})
	w.statusLock.Lock()
	w.ws = client
	w.statusLock.Unlock()
	client.OnMessage(ctx, func(data []byte) {
		util.Go(ctx, fmt.Sprintf("<%s> onMessage", w.getHostName(ctx)), func() {
			w.onMessage(string(data))
		})
	})
	const maxAttempts = 30
	const baseDelay = 200 * time.Millisecond
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		connErr := client.Connect(ctx)
		if connErr == nil {
			return nil
		}
		// An older host may still accept unauthenticated connections, so stop it immediately.
		if errors.Is(connErr, util.ErrWebsocketHandshake) {
			return connErr
		}
		lastErr = connErr
		if attempt == maxAttempts {
			util.GetLogger().Error(ctx, fmt.Sprintf("<%s> failed to connect to host after %d attempts: %s", w.getHostName(ctx), maxAttempts, diagnostic.ErrorKind(connErr)))
			break
		}
		util.GetLogger().Info(ctx, fmt.Sprintf("<%s> failed to connect to host (attempt %d/%d): %s", w.getHostName(ctx), attempt, maxAttempts, diagnostic.ErrorKind(connErr)))
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(time.Duration(attempt) * baseDelay):
		}
	}

	return fmt.Errorf("failed to connect to host websocket on port %d after %d attempts: %w", port, maxAttempts, lastErr)
}

func (w *WebsocketHost) onMessage(data string) {
	ctx := util.NewTraceContext()
	var envelope struct {
		Id      string
		Method  string
		TraceId string
		Type    JsonRpcType
	}
	if err := json.Unmarshal([]byte(data), &envelope); err != nil {
		util.GetLogger().Error(ctx, "failed to unmarshal host message envelope: "+diagnostic.ErrorKind(err))
		return
	}

	if envelope.Type == JsonRpcTypeSystemLog {
		traceId := gjson.Get(data, "TraceId").String()
		level := gjson.Get(data, "Level").String()
		msg := gjson.Get(data, "Message").String()

		logCtx := util.WithComponentContext(util.NewTraceContextWith(traceId), fmt.Sprintf("%s HOST", w.host.GetRuntime(ctx)))
		if level == "error" {
			util.GetLogger().Error(logCtx, "host reported an error")
		}
		if level == "warn" || level == "warning" {
			util.GetLogger().Warn(logCtx, "host reported a warning")
		}
		util.GetLogger().Debug(logCtx, msg)
	} else if envelope.Type == JsonRpcTypeRequest {
		var request JsonRpcRequest
		unmarshalErr := json.Unmarshal([]byte(data), &request)
		if unmarshalErr != nil {
			// The envelope remains usable when Params has the wrong wire type.
			w.sendPluginResponse(util.NewTraceContextWith(envelope.TraceId), JsonRpcRequest{Id: envelope.Id, Method: envelope.Method}, nil, fmt.Errorf("failed to unmarshal request: %w", unmarshalErr))
			return
		}

		w.handleRequestFromPlugin(util.NewTraceContextWith(request.TraceId), request)
	} else if envelope.Type == JsonRpcTypeResponse {
		var response JsonRpcResponse
		unmarshalErr := json.Unmarshal([]byte(data), &response)
		if unmarshalErr != nil {
			util.GetLogger().Error(ctx, fmt.Sprintf("<%s> failed to unmarshal response: %s", w.getHostName(ctx), diagnostic.ErrorKind(unmarshalErr)))
			return
		}

		w.handleResponseFromPlugin(util.NewTraceContextWith(response.TraceId), response)
	} else {
		util.GetLogger().Error(ctx, fmt.Sprintf("<%s> unrecognized host message, bytes=%d", w.getHostName(ctx), len(data)))
	}
}

func (w *WebsocketHost) handleResponseFromPlugin(ctx context.Context, response JsonRpcResponse) {
	resultChan, exist := w.requestMap.Load(response.Id)
	if !exist {
		util.GetLogger().Error(ctx, fmt.Sprintf("%s failed to find request id: %s", w.getHostName(ctx), response.Id))
		return
	}

	select {
	case resultChan <- response:
	default:
		util.GetLogger().Debug(ctx, "late or duplicate host response")
	}
}

func (w *WebsocketHost) ProcessMembers() ([]processmemory.DescendantProcess, error) {
	w.statusLock.RLock()
	p := w.hostProcess
	w.statusLock.RUnlock()
	if p == nil {
		return nil, nil
	}
	select {
	case <-p.done:
		return nil, nil
	default:
		return p.group.members()
	}
}

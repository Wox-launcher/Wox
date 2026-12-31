import { logger } from "./logger"
import path from "path"
import { PluginAPI } from "./pluginAPI"
import {
  ActionContext,
  Context,
  FormActionContext,
  MapString,
  Plugin,
  PluginInitParams,
  type RefreshProvider,
  InvokePluginToolHandlerResult,
  Query,
  QueryEnv,
  QueryResponse,
  QueryReturn,
  Result,
  Selection,
  MRUData,
  RestoreQueryResultRequest,
  DragOutEvent,
  DragOutStatus
} from "@wox-launcher/wox-plugin"
import type { HostConnection } from "./ipc"
import { AI } from "@wox-launcher/wox-plugin/types/ai"
import { PluginInstance, PluginJsonRpcRequest, ToolbarMsgActionContext } from "./types"
import { assertPathWithinDirectory, evictCommonJSModule, getPluginExport, loadCommonJSModule } from "./singleFile"
import { ResultActions } from "./resultActions"

export const pluginInstances = new Map<PluginJsonRpcRequest["PluginId"], PluginInstance>()

export const PluginJsonRpcTypeRequest: string = "WOX_JSONRPC_REQUEST"
export const PluginJsonRpcTypeResponse: string = "WOX_JSONRPC_RESPONSE"
export const PluginJsonRpcTypeSystemLog: string = "WOX_JSONRPC_SYSTEM_LOG"

const legacyQueryReturnWarnings = new Set<string>()

function parseJsonParam<T>(raw: string | undefined, fallback: T): T {
  if (!raw) {
    return fallback
  }
  try {
    return JSON.parse(raw) as T
  } catch {
    return fallback
  }
}

function parseContextData(raw?: string): MapString {
  if (!raw) {
    return {}
  }
  try {
    return JSON.parse(raw) as MapString
  } catch {
    return {}
  }
}

function normalizeQueryResponse(ctx: Context, pluginName: string, rawResponse: QueryReturn | undefined | null): QueryResponse {
  if (!rawResponse) {
    logger.info(ctx, `plugin query didn't return results`)
    return { Results: [], Refinements: [], Layout: {} }
  }

  // Compatibility bridge: old SDK plugins returned Result[] directly. The
  // host keeps that deprecated shape working, but Go core only receives the
  // new QueryResponse object so future query-scoped metadata has one path.
  if (Array.isArray(rawResponse)) {
    if (!legacyQueryReturnWarnings.has(pluginName)) {
      legacyQueryReturnWarnings.add(pluginName)
      logger.info(ctx, `returned deprecated Result[] from query(); return QueryResponse instead`)
    }
    return { Results: rawResponse, Refinements: [], Layout: {} }
  }

  return {
    Results: rawResponse.Results ?? [],
    Refinements: rawResponse.Refinements ?? [],
    Layout: rawResponse.Layout ?? {},
    EmptyState: rawResponse.EmptyState,
    PluginPreview: rawResponse.PluginPreview
  }
}

// Dispatch and completion are separate frames so long-running callbacks can acquire leases after the ACK.
function userTask(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection, callback: () => unknown) {
  const task = Promise.resolve()
    .then(callback)
    .catch(() => logger.error(ctx, "plugin callback failed"))
  const id = request.Params.TaskCompletionId
  if (id)
    void task.finally(() => {
      if (ws.connected) ws.send(JSON.stringify({ Type: PluginJsonRpcTypeResponse, Id: id, TraceId: request.TraceId, Method: request.Method }))
    })
}

// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore
export async function handleRequestFromWox(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection): unknown {
  if (request.Method === "ping") return true
  if (request.Method === "cancelQuery") {
    const controller = activeQueries.get(request.Params.RequestId)
    activeQueries.delete(request.Params.RequestId)
    controller?.abort()
    pluginInstances.get(request.PluginId)?.ResultActions.release(request.SessionId ?? "", request.QueryId ?? "")
    return
  }
  if (request.SessionId) ctx.Values.SessionId = request.SessionId
  if (request.QueryId) ctx.Values.QueryId = request.QueryId
  if (request.Method === "releaseQueryResults") {
    for (const instance of Array.from(pluginInstances.values())) {
      instance.ResultActions.release(request.SessionId ?? "", request.QueryId ?? "")
    }
    return
  }
  if (request.Method === "retireToolbarSnapshot") {
    pluginInstances.get(request.PluginId)?.ToolbarMsgActions.delete(request.Params.HostSnapshotId)
    return
  }
  logger.info(ctx, `invoke method: ${request.Method}`)

  switch (request.Method) {
    case "scheduled":
      await manifestHandler(request)(ctx)
      return null
    case "loadPlugin":
      return loadPlugin(ctx, request)
    case "init":
      return initPlugin(ctx, request, ws)
    case "query":
      return runQuery(ctx, request)
    case "action":
      return action(ctx, request, ws)
    case "formAction":
      return formAction(ctx, request, ws)
    case "toolbarMsgAction":
      return toolbarMsgAction(ctx, request, ws)
    case "hotkeyEvent": {
      const callback = pluginInstances.get(request.PluginId)?.API?.hotkeyCallbacks.get(request.Params.CallbackID)
      userTask(ctx, request, ws, () => callback?.(ctx, JSON.parse(request.Params.Event)))
      return
    }
    case "windowEvent": {
      const api = pluginInstances.get(request.PluginId)?.API
      const window = api?.windowCallbacks.get(request.Params.CallbackID)
      if (request.Params.Release === "true") {
        window?.release()
        api?.windowCallbacks.delete(request.Params.CallbackID)
      } else if (window) await window.event(ctx, JSON.parse(request.Params.Event))
      return
    }
    case "openSettingPage":
    case "settingPageReady":
    case "settingPageEvent":
    case "releaseSettingPage":
      return pluginInstances.get(request.PluginId)?.API.settingPageMessage(ctx, request.Method, JSON.parse(request.Params.Page))
    case "woxviewPreviewEvent": {
      const instance = pluginInstances.get(request.PluginId)
      const event = JSON.parse(request.Params.Event)
      const cached = request.Params.ResultId.startsWith("plugin-preview:")
        ? instance?.ResultActions.pluginPreview(ctx, request.Params.ResultId, request.Params.DocumentID, event.Type === "show", instance.API)
        : instance?.ResultActions.forContext(ctx, request.Params.ResultId)?.previews.get(request.Params.ResultId)
      if (cached && cached.id === request.Params.DocumentID) await cached.callback(ctx, event)
      return
    }
    case "releasePluginPreview": {
      pluginInstances.get(request.PluginId)?.ResultActions.releasePluginPreview(request.SessionId ?? "", request.QueryId ?? "", request.Params.ResultId, request.Params.DocumentID)
      return
    }
    case "toastMsgAction": {
      const api = pluginInstances.get(request.PluginId)?.API
      const callback = api?.toastCallbacks.get(request.Params.CallbackId)
      api?.toastCallbacks.delete(request.Params.CallbackId)
      if (request.Params.Invoke === "true" && callback) await callback(ctx, { ContextData: parseContextData(request.Params.ContextData) })
      return
    }
    case "unloadPlugin":
      return unloadPlugin(ctx, request)
    case "onPluginSettingChange":
      return onPluginSettingChange(ctx, request)
    case "onGetDynamicSetting":
      return onGetDynamicSetting(ctx, request)
    case "onDeepLink":
      if (request.Params.TaskCompletionId) return userTask(ctx, request, ws, () => onDeepLink(ctx, request))
      return onDeepLink(ctx, request)
    case "onUnload":
      return onUnload(ctx, request)
    case "onEnterPluginQuery":
      return onEnterPluginQuery(ctx, request)
    case "onLeavePluginQuery":
      return onLeavePluginQuery(ctx, request)
    case "onDragOut":
      return onDragOut(ctx, request)
    case "onLLMStream":
      return onLLMStream(ctx, request)
    case "onHttpRequestEvent": {
      const api = pluginInstances.get(request.PluginId)?.API
      const callbackId = request.Params.callbackId
      const callback = api?.httpRequestCallbacks.get(callbackId)
      if (!callback) return { Continue: true }
      const event = JSON.parse(request.Params.event)
      const terminal = event.Type === "completed" || event.Type === "failed" || event.Type === "canceled"
      if (terminal) api?.httpRequestCallbacks.delete(callbackId)
      const res = await callback(ctx, event)
      if (res === false) {
        api?.httpRequestCallbacks.delete(callbackId)
        return { Continue: false }
      }
      return { Continue: true }
    }
    case "onSpeechEvent": {
      const api = pluginInstances.get(request.PluginId)?.API
      const callbackId = request.Params.callbackId
      const callback = api?.speechCallbacks.get(callbackId)
      if (!callback) return
      const event = JSON.parse(request.Params.event)
      const terminal = event.Type === "completed" || event.Type === "canceled" || event.Type === "failed"
      if (terminal) api?.speechCallbacks.delete(callbackId)
      await callback(ctx, event)
      return
    }
    case "unifiedRefresh": {
      const instance = pluginInstances.get(request.PluginId)?.Plugin as (Plugin & Partial<RefreshProvider>) | undefined
      if (typeof instance?.refresh !== "function") throw new Error("Unified refresh handler is unavailable")
      return instance.refresh(ctx, JSON.parse(request.Params.Option))
    }
    case "getWidgetSnapshots": {
      const instance = pluginInstances.get(request.PluginId)?.Plugin
      if (!instance?.getWidgetSnapshots) throw new Error("Widget handler getWidgetSnapshots is unavailable")
      return instance.getWidgetSnapshots(ctx, JSON.parse(request.Params.Option))
    }
    case "runWidgetAction": {
      const instance = pluginInstances.get(request.PluginId)?.Plugin
      if (!instance?.runWidgetAction) throw new Error("Widget handler runWidgetAction is unavailable")
      return instance.runWidgetAction(ctx, JSON.parse(request.Params.Option))
    }
    case "restoreQueryResult":
      return onRestoreQueryResult(ctx, request)
    case "onMRURestore":
      return onMRURestore(ctx, request)
    case "onExecuteResultAction":
    case "onSubmitResultActionForm":
      return onRegisteredResultAction(ctx, request)
    case "onInvokePluginTool":
      return onInvokePluginTool(ctx, request)
    default:
      logger.info(ctx, `unknown method handler: ${request.Method}`)
      throw new Error(`unknown method handler: ${request.Method}`)
  }
}

// Resolve public methods on the plugin or its class. Exclude built-in Object methods.
function manifestHandler<T = void>(request: PluginJsonRpcRequest): (...args: unknown[]) => T | Promise<T> {
  const plugin = pluginInstances.get(request.PluginId)?.Plugin
  const name = request.Params.Handler
  if (typeof name !== "string" || !plugin || !/^[A-Za-z][A-Za-z0-9_]*$/.test(name) || name in Object.prototype) throw new Error("Invalid manifest handler")
  const fn = Reflect.get(plugin, name)
  if (typeof fn !== "function") throw new Error(`Missing manifest handler: ${name}`)
  return fn.bind(plugin)
}

let hostClaimed = false

async function loadPlugin(ctx: Context, request: PluginJsonRpcRequest) {
  // Claim before importing user code so concurrent or failed imports cannot share an interpreter.
  if (hostClaimed) throw new Error("Host process already claimed")
  hostClaimed = true
  const pluginDirectory = request.Params.PluginDirectory
  const entry = request.Params.Entry
  const entryMode = request.Params.EntryMode || "package"
  const modulePath = path.join(pluginDirectory, entry)
  const pluginExport = await loadPluginExport(ctx, request, modulePath, entryMode)

  logger.info(ctx, `load plugin successfully`)
  pluginInstances.set(request.PluginId, {
    Plugin: pluginExport as Plugin,
    API: {} as PluginAPI,
    ModulePath: modulePath,
    ResultActions: new ResultActions(),
    ToolbarMsgActions: new Map()
  })
}

async function loadPluginExport(ctx: Context, request: PluginJsonRpcRequest, modulePath: string, entryMode: string): Promise<unknown> {
  if (entryMode === "singleFile") {
    const resolvedPath = assertPathWithinDirectory(modulePath, request.Params.PluginDirectory)
    return getPluginExport(loadCommonJSModule(resolvedPath) as { plugin?: unknown; default?: { plugin?: unknown } })
  }

  const module = await import(modulePath)
  try {
    return getPluginExport(module)
  } catch (error) {
    logger.error(ctx, `plugin doesn't export plugin object`)
    throw error
  }
}

async function unloadPlugin(ctx: Context, request: PluginJsonRpcRequest) {
  const pluginInstance = pluginInstances.get(request.PluginId)
  if (pluginInstance === undefined || pluginInstance === null) {
    logger.error(ctx, `plugin instance not found`)
    throw new Error(`plugin instance not found: ${request.PluginName}`)
  }

  await pluginInstance.API?.stopPluginTools?.()
  pluginInstance.ResultActions.close()
  pluginInstance.API?.toastCallbacks?.clear()
  pluginInstance.API?.releaseHotkeys?.()
  pluginInstance.API?.releaseWindows?.()
  pluginInstance.API?.releaseSettingPages?.()
  pluginInstance.API?.releaseResultActions?.()
  pluginInstance.API?.pluginToolCallbacks?.clear()
  pluginInstance.API?.pluginToolCallbackIds?.clear()
  evictCommonJSModule(pluginInstance.ModulePath)
  pluginInstances.delete(request.PluginId)

  logger.info(ctx, `unload plugin successfully`)
}

function getMethod<M extends keyof Plugin>(ctx: Context, request: PluginJsonRpcRequest, methodName: M): Plugin[M] {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const method = plugin.Plugin[methodName]
  if (method === undefined) {
    logger.info(ctx, `plugin method not found`)
    throw new Error(`plugin method not found: ${request.PluginName}`)
  }

  return method
}

async function initPlugin(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const init = getMethod(ctx, request, "init")
  const pluginApi = new PluginAPI(ws, request.PluginId, request.PluginName, plugin.ResultActions)
  plugin.API = pluginApi
  const initParams: PluginInitParams = { API: pluginApi, PluginDirectory: request.Params.PluginDirectory, BackgroundAllowed: request.Params.BackgroundAllowed === "true" }
  return init.call(plugin.Plugin, ctx, initParams)
}

async function onPluginSettingChange(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const settingKey = request.Params.Key
  const settingValue = request.Params.Value
  const callbackId = request.Params.CallbackId
  plugin.API.settingChangeCallbacks.get(callbackId)?.(ctx, settingKey, settingValue)
}

async function onGetDynamicSetting(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const settingKey = request.Params.Key
  const callbackId = request.Params.CallbackId
  const setting = plugin.API.getDynamicSettingCallbacks.get(callbackId)?.(ctx, settingKey)
  if (setting === undefined || setting === null) {
    logger.error(ctx, `dynamic setting not found`)
    throw new Error(`dynamic setting not found: ${settingKey}`)
  }

  return setting
}

async function onDeepLink(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  const params = JSON.parse(request.Params.Arguments) as MapString
  await plugin.API.deepLinkCallbacks.get(callbackId)?.(ctx, params)
}

async function onUnload(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  await plugin.API.stopPluginTools()
  plugin.API.toastCallbacks.clear()
  plugin.API.releaseHotkeys()
  plugin.API.releaseWindows()
  plugin.API.releaseStreamCallbacks()
  await plugin.API.unloadCallbacks.get(callbackId)?.(ctx)
}

async function onEnterPluginQuery(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  await plugin.API.enterPluginQueryCallbacks.get(callbackId)?.(ctx)
}

async function onLeavePluginQuery(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  await plugin.API.leavePluginQueryCallbacks.get(callbackId)?.(ctx)
}

async function onDragOut(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  let event: DragOutEvent = { ResultId: "", Files: [], Status: "cancel" }
  const rawEvent = request.Params.Event
  if (rawEvent) {
    try {
      event = parseDragOutEvent(JSON.parse(rawEvent))
    } catch {
      logger.error(ctx, `failed to parse drag out event`)
    }
  }
  await plugin.API.dragOutCallbacks.get(callbackId)?.(ctx, event)
}

function parseDragOutEvent(raw: unknown): DragOutEvent {
  const payload = raw && typeof raw === "object" ? (raw as { ResultId?: unknown; Files?: unknown; Status?: unknown }) : {}
  const files = Array.isArray(payload.Files) ? payload.Files.filter((item): item is string => typeof item === "string") : []
  return {
    ResultId: typeof payload.ResultId === "string" ? payload.ResultId : "",
    Files: files,
    Status: parseDragOutStatus(payload.Status)
  }
}

function parseDragOutStatus(status: unknown): DragOutStatus {
  if (status === "success" || status === "cancel" || status === "cancel_in_source") {
    return status
  }
  return "cancel"
}

async function onLLMStream(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const callbackId = request.Params.CallbackId
  const streamType = request.Params.StreamType as AI.ChatStreamDataType
  const data = request.Params.Data
  const reasoning = request.Params.Reasoning ?? ""
  const callbackFunc = plugin.API.llmStreamCallbacks.get(callbackId)
  if (callbackFunc === undefined || callbackFunc === null) {
    logger.error(ctx, `llm stream callback not found: ${callbackId}`)
    throw new Error(`llm stream callback not found: ${callbackId}`)
  }

  // Release before invoking plugin code so a throwing terminal callback cannot leak.
  if (streamType === "finished" || streamType === "error") {
    plugin.API.llmStreamCallbacks.delete(callbackId)
  }
  callbackFunc({
    Status: streamType,
    Data: data,
    Reasoning: reasoning,
    ToolCalls: [] // currently we don't support toolcalls from host
  })
}

const MAX_CONCURRENT_QUERIES_PER_SESSION = 4
const activeQueries = new Map<string, AbortController>()
const activeQueryCounts = new Map<string, number>()

// A new query can start while an older promise unwinds. Cancellation targets its RPC only,
// while the per-session cap bounds uncooperative plugins that ignore AbortSignal.
async function runQuery(ctx: Context, request: PluginJsonRpcRequest) {
  const slotKey = JSON.stringify([request.PluginId, request.SessionId ?? request.Params.SessionId ?? ""])
  if ((activeQueryCounts.get(slotKey) ?? 0) >= MAX_CONCURRENT_QUERIES_PER_SESSION) {
    await new Promise<void>(resolve => setImmediate(resolve))
  }
  if ((activeQueryCounts.get(slotKey) ?? 0) >= MAX_CONCURRENT_QUERIES_PER_SESSION) {
    return { Results: [], QuerySkipped: true }
  }
  const controller = new AbortController()
  activeQueries.set(request.Id, controller)
  activeQueryCounts.set(slotKey, (activeQueryCounts.get(slotKey) ?? 0) + 1)
  ctx.Signal = controller.signal
  try {
    return await query(ctx, request)
  } catch (error) {
    if (!controller.signal.aborted) throw error
    return { Results: [] }
  } finally {
    activeQueries.delete(request.Id)
    const remaining = (activeQueryCounts.get(slotKey) ?? 1) - 1
    if (remaining <= 0) {
      activeQueryCounts.delete(slotKey)
    } else {
      activeQueryCounts.set(slotKey, remaining)
    }
  }
}

async function query(ctx: Context, request: PluginJsonRpcRequest) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const query = getMethod(ctx, request, "query")

  const sessionId = request.SessionId ?? request.Params.SessionId ?? ""
  const queryId = request.QueryId ?? request.Params.QueryId ?? request.Params.Id ?? ""
  ctx.Values.SessionId = sessionId
  ctx.Values.QueryId = queryId
  if (!queryId) plugin.ResultActions.release(sessionId, queryId)
  const callbacks = plugin.ResultActions.begin(sessionId, queryId, request.ManagedQuery === true)

  const rawResponse = await query.call(plugin.Plugin, ctx, {
    Id: queryId,
    SessionId: sessionId,
    Type: request.Params.Type,
    RawQuery: request.Params.RawQuery,
    QueryHint: parseJsonParam<Query["QueryHint"]>(request.Params.QueryHint, undefined),
    TriggerKeyword: request.Params.TriggerKeyword,
    Command: request.Params.Command,
    Search: request.Params.Search,
    Selection: parseJsonParam<Selection>(request.Params.Selection, {} as Selection),
    Env: parseJsonParam<QueryEnv>(request.Params.Env, {} as QueryEnv),
    Refinements: parseJsonParam<Record<string, string>>(request.Params.Refinements, {}),
    ContextData: parseJsonParam<Record<string, string>>(request.Params.ContextData, {}),
    IsGlobalQuery: () => request.Params.Type === "input" && request.Params.TriggerKeyword === ""
  } as Query)

  const response = normalizeQueryResponse(ctx, request.PluginName, rawResponse)

  response.Results.forEach(result => {
    callbacks.cache(result, false, ctx, plugin.API)
  })
  if (response.PluginPreview) plugin.ResultActions.stagePluginPreview(sessionId, queryId, `plugin-preview:${request.PluginId}`, response.PluginPreview)
  if (ctx.Signal?.aborted) return { Results: [] }

  return response
}

async function action(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const cached = plugin.ResultActions.forContext(ctx, request.Params.ResultId)?.results.get(request.Params.ResultId)?.get(request.Params.ActionId)
  const pluginAction = cached?.Type !== "form" ? cached?.Action : undefined
  if (pluginAction === undefined || pluginAction === null) {
    logger.error(ctx, `plugin action not found`)
    if (request.Params.TaskCompletionId) throw new Error("plugin action not found")
    return
  }

  const actionContext: ActionContext = {
    ResultId: request.Params.ResultId,
    ResultActionId: request.Params.ResultActionId ?? request.Params.ActionId,
    ContextData: parseContextData(request.Params.ContextData)
  }

  userTask(ctx, request, ws, () => pluginAction(ctx, actionContext))

  return
}

async function toolbarMsgAction(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const snapshots = plugin.ToolbarMsgActions
  const snapshotId = request.Params.HostSnapshotId
  const pluginAction = snapshotId
    ? snapshots.get(snapshotId)?.get(request.Params.ActionId)
    : Array.from(snapshots.values())
        .reverse()
        .map(actions => actions.get(request.Params.ActionId))
        .find(Boolean)
  if (pluginAction === undefined || pluginAction === null) {
    logger.error(ctx, `toolbar msg action not found`)
    if (request.Params.TaskCompletionId) throw new Error("toolbar msg action not found")
    return
  }

  const actionContext: ToolbarMsgActionContext = {
    ToolbarMsgId: request.Params.ToolbarMsgId,
    ToolbarMsgActionId: request.Params.ToolbarMsgActionId ?? request.Params.ActionId,
    ContextData: parseContextData(request.Params.ContextData)
  }

  userTask(ctx, request, ws, () => pluginAction(ctx, actionContext))
}

async function formAction(ctx: Context, request: PluginJsonRpcRequest, ws: HostConnection) {
  const plugin = pluginInstances.get(request.PluginId)
  if (plugin === undefined || plugin === null) {
    logger.error(ctx, `plugin not found, forget to load plugin?`)
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  const cached = plugin.ResultActions.forContext(ctx, request.Params.ResultId)?.results.get(request.Params.ResultId)?.get(request.Params.ActionId)
  const pluginAction = cached?.Type === "form" ? cached.OnSubmit : undefined
  if (pluginAction === undefined || pluginAction === null) {
    logger.error(ctx, `plugin form action not found`)
    if (request.Params.TaskCompletionId) throw new Error("plugin form action not found")
    return
  }

  const values = JSON.parse(request.Params.Values ?? "{}") as Record<string, string>
  const actionContext: FormActionContext = {
    ResultId: request.Params.ResultId,
    ResultActionId: request.Params.ResultActionId ?? request.Params.ActionId,
    ContextData: parseContextData(request.Params.ContextData),
    Values: values ?? {}
  }

  userTask(ctx, request, ws, () => pluginAction(ctx, actionContext))

  return
}

async function onRestoreQueryResult(ctx: Context, request: PluginJsonRpcRequest): Promise<Result | null> {
  const pluginInstance = pluginInstances.get(request.PluginId)
  if (!pluginInstance) {
    throw new Error(`plugin instance not found: ${request.PluginId}`)
  }

  const restoreFn = pluginInstance.Plugin.restoreQueryResult
  if (typeof restoreFn !== "function") {
    throw new Error(`plugin ${request.PluginId} does not implement restoreQueryResult`)
  }

  const rawRequest = request.Params.Request ?? "{}"
  const parsed = typeof rawRequest === "string" ? JSON.parse(rawRequest) : rawRequest
  const req: RestoreQueryResultRequest = {
    IdentityKey: parsed.IdentityKey ?? "",
    Data: typeof parsed.Data === "string" ? parseContextData(parsed.Data) : parsed.Data ?? {},
    Title: parsed.Title ?? "",
    SubTitle: parsed.SubTitle ?? "",
    Icon: parsed.Icon ?? { ImageType: "absolute", ImageData: "" },
    Env: parsed.Env ?? { ActiveWindowTitle: "", ActiveWindowPid: 0, ActiveWindowIcon: { ImageType: "absolute", ImageData: "" }, ActiveBrowserUrl: "" }
  }

  const callbacks = pluginInstance.ResultActions.begin(request.SessionId ?? "", request.QueryId ?? "", request.ManagedQuery === true)
  try {
    const result = await restoreFn.call(pluginInstance.Plugin, ctx, req)
    if (result) {
      if (request.Params.ResultId) result.Id = request.Params.ResultId
      callbacks.cache(result, false, ctx, pluginInstance.API)
    }
    return result
  } catch (error) {
    logger.error(ctx, `restoreQueryResult error`)
    throw error
  }
}

async function onMRURestore(ctx: Context, request: PluginJsonRpcRequest): Promise<Result | null> {
  const pluginInstance = pluginInstances.get(request.PluginId)
  if (!pluginInstance) {
    throw new Error(`plugin instance not found: ${request.PluginId}`)
  }

  const callbackId = request.Params.CallbackId
  const rawMRUData = request.Params.MRUData ?? "{}"
  const mruDataRaw = JSON.parse(rawMRUData)

  // Convert raw data to MRUData type
  const mruData: MRUData = {
    PluginID: mruDataRaw.PluginID ?? "",
    Title: mruDataRaw.Title ?? "",
    SubTitle: mruDataRaw.SubTitle ?? "",
    Icon: mruDataRaw.Icon ?? { ImageType: "absolute", ImageData: "" },
    ContextData: typeof mruDataRaw.ContextData === "string" ? parseContextData(mruDataRaw.ContextData) : mruDataRaw.ContextData ?? {}
  }

  const callback = pluginInstance.API.mruRestoreCallbacks.get(callbackId)
  if (!callback) {
    throw new Error(`MRU restore callback not found: ${callbackId}`)
  }

  const callbacks = pluginInstance.ResultActions.begin(request.SessionId ?? "", request.QueryId ?? "", request.ManagedQuery === true)

  try {
    const result = await callback(ctx, mruData)
    if (result) {
      if (request.Params.ResultId) result.Id = request.Params.ResultId
      callbacks.cache(result, false, ctx, pluginInstance.API)
    }
    return result
  } catch (error) {
    logger.error(ctx, `MRU restore callback error`)
    throw error
  }
}

// The callback token belongs to one plugin instance and one descriptor revision.
async function onRegisteredResultAction(ctx: Context, request: PluginJsonRpcRequest) {
  const api = pluginInstances.get(request.PluginId)?.API
  const option = api?.registeredResultActions.get(request.Params.CallbackId)
  const callback = request.Params.Handler ? manifestHandler(request) : request.Method === "onSubmitResultActionForm" ? option?.OnSubmit : option?.Handler
  if (!api || api.pluginToolsStopping || !callback) throw new Error("Result action is unavailable")
  const subject = JSON.parse(request.Params.ActionContext)
  const pending = Promise.resolve().then(() => callback(ctx, subject))
  api.pluginToolCalls.add(pending)
  try {
    await pending
    return true
  } finally {
    api.pluginToolCalls.delete(pending)
  }
}

async function onInvokePluginTool(ctx: Context, request: PluginJsonRpcRequest) {
  // Echo only the opaque parent token; Core retains the actual call chain and deadline.
  ctx.Set("PluginToolCallId", request.Params.PluginToolCallId ?? "")
  const plugin = pluginInstances.get(request.PluginId)
  if (!plugin) {
    throw new Error(`plugin not found: ${request.PluginName}, forget to load plugin?`)
  }

  if (plugin.API.pluginToolsStopping) {
    return { Error: { Code: "PLUGIN_UNAVAILABLE", Message: "plugin is unloading" } }
  }

  const callbackId = request.Params.CallbackId
  const callback = request.Params.Handler ? manifestHandler<InvokePluginToolHandlerResult>(request) : plugin.API.pluginToolCallbacks.get(callbackId)
  if (!callback) {
    throw new Error(`plugin tool callback not found: ${callbackId}`)
  }

  // Schedule after tracking so even a synchronous handler cannot race unload admission.
  const execution = Promise.resolve().then(() =>
    callback(ctx, {
      Arguments: parseJsonParam<Record<string, unknown>>(request.Params.Arguments, {})
    })
  )
  plugin.API.pluginToolCalls.add(execution)
  try {
    const result = await execution
    if (result?.Error) {
      return { Output: undefined, Error: result.Error }
    }
    return { Output: result?.Output ?? {}, Error: null }
  } catch (error) {
    logger.error(ctx, `plugin tool failed`)
    return { Output: undefined, Error: { Code: "EXECUTION_FAILED", Message: String(error) } }
  } finally {
    plugin.API.pluginToolCalls.delete(execution)
  }
}

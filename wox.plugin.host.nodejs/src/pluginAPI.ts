import { createWoxView } from "@wox-launcher/wox-plugin"
import type { RegisterSettingPageOption, RegisterSettingPageResult, UnregisterSettingPageOption, UnregisterSettingPageResult, SettingPage, WoxViewEventData } from "@wox-launcher/wox-plugin"
import type { HotkeyEvent, OnHotkeyOption, OnHotkeyResult, UpdatePluginPreviewDataOption, UpdatePluginPreviewDataResult } from "@wox-launcher/wox-plugin"
import { WindowProxy } from "./pluginWindow"
import type { CreateWindowOption, CreateWindowResult } from "@wox-launcher/wox-plugin"
import { ResultActions } from "./resultActions"
import {
  ChangeQueryParam,
  Context,
  CopyParams,
  PasteOption,
  PasteResult,
  MapString,
  PublicAPI,
  MarkAttentionReadOption,
  MarkAttentionReadResult,
  PushAttentionRequest,
  Query,
  RefreshQueryParam,
  Result,
  ResultAction,
  ScreenshotOption,
  ScreenshotResult,
  GetThemeColorsOption,
  GetThemeColorsResult,
  OSPermissionOption,
  OSPermissionResult,
  AcquireKeepAliveOption,
  AcquireKeepAliveResult,
  ReleaseKeepAliveOption,
  ReleaseKeepAliveResult,
  RegisterTriggerKeywordOption,
  RegisterTriggerKeywordResult,
  GetTriggerKeywordsOption,
  GetTriggerKeywordsResult,
  GetPluginInfoOption,
  GetPluginInfoResult,
  DragOutEvent,
  DragOutListenOption,
  DragOutListenResult,
  UnregisterTriggerKeywordOption,
  UnregisterTriggerKeywordResult,
  RegisterResultActionOption,
  RegisterResultActionResult,
  UnregisterResultActionOption,
  UnregisterResultActionResult,
  RegisterPluginToolOption,
  RegisterPluginToolResult,
  UnregisterPluginToolOption,
  UnregisterPluginToolResult,
  ListPluginToolsOption,
  ListPluginToolsResult,
  InvokePluginToolOption,
  InvokePluginToolResult,
  PluginToolHandler,
  ListSettingsOption,
  ListSettingsResult,
  SetSettingsOption,
  SetSettingsResult,
  MatchStringsOption,
  MatchStringsResult,
  GetDataFolderOption,
  GetDataFolderResult,
  ReadDataFileOption,
  ReadDataFileResult,
  WriteDataFileOption,
  WriteDataFileResult,
  DeleteDataFileOption,
  DeleteDataFileResult,
  ListDataFilesOption,
  ListDataFilesResult,
  CopyFileToDataOption,
  CopyFileToDataResult,
  EnsureDataFileOption,
  EnsureDataFileResult,
  SyncDataFileOption,
  SyncDataFileResult,
  OpenDataFileOption,
  OpenDataFileResult,
  SetSettingOption,
  SetSettingResult,
  ConfirmOption,
  ConfirmResult,
  ShowToastMsgOption,
  ShowToastMsgResult,
  UpdatableResult,
  WoxPreview,
  RemoveResultOption,
  RemoveResultResult,
  ReadFileOption,
  ReadFileResult,
  StartHttpRequestOption,
  StartHttpRequestResult,
  CancelHttpRequestOption,
  CancelHttpRequestResult,
  GetHttpRequestStatusOption,
  GetHttpRequestStatusResult,
  HttpRequestEvent,
  GetClipboardRevisionOption,
  GetClipboardRevisionResult,
  CopyIfUnchangedOption,
  CopyIfUnchangedResult,
  SpeakTextOption,
  SpeakTextResult,
  StopSpeechOption,
  StopSpeechResult,
  ListSpeechVoicesOption,
  ListSpeechVoicesResult,
  SpeechEvent
} from "@wox-launcher/wox-plugin"
import type { HostConnection } from "./ipc"
import * as crypto from "crypto"
import { currentConnection, waitingForResponse } from "./connection"
import Deferred from "promise-deferred"
import { logger } from "./logger"
import { MetadataCommand, PluginSettingDefinitionItem } from "@wox-launcher/wox-plugin/types/setting"
import { AI } from "@wox-launcher/wox-plugin/types/ai"
import { MRUData } from "@wox-launcher/wox-plugin"
import { PluginJsonRpcTypeRequest, pluginInstances } from "./jsonrpc"
import { PluginJsonRpcRequest } from "./types"

// Core stores conversation images as WoxImage. The SDK accepts raw PNG bytes.
function aiConversationPayload(conversation: AI.Conversation): Record<string, unknown> {
  const payload: Record<string, unknown> = {
    Role: conversation.Role,
    Text: conversation.Text,
    Timestamp: conversation.Timestamp
  }
  if (conversation.Reasoning) {
    payload.Reasoning = conversation.Reasoning
  }
  if (conversation.ToolCallInfo) {
    payload.ToolCallInfo = conversation.ToolCallInfo
  }
  if (conversation.Images && conversation.Images.length > 0) {
    payload.Images = conversation.Images.map(image => ({
      ImageType: "base64",
      ImageData: `data:image/png;base64,${Buffer.from(image).toString("base64")}`
    }))
  }
  return payload
}

// TimeoutMs is the plugin-facing unit. Core stores LoopPolicy.Timeout as nanoseconds.
function aiChatOptionsPayload(options: AI.ChatOptions | undefined): Record<string, unknown> {
  if (!options) {
    return {}
  }
  const payload: Record<string, unknown> = {}
  if (options.ThinkingMode) {
    payload.ThinkingMode = options.ThinkingMode
  }
  if (options.LoopPolicy) {
    const policy: Record<string, unknown> = {}
    if (options.LoopPolicy.MaxIterations !== undefined) {
      policy.MaxIterations = options.LoopPolicy.MaxIterations
    }
    if (options.LoopPolicy.RetryOnFailure !== undefined) {
      policy.RetryOnFailure = options.LoopPolicy.RetryOnFailure
    }
    if (options.LoopPolicy.MaxRetries !== undefined) {
      policy.MaxRetries = options.LoopPolicy.MaxRetries
    }
    if (options.LoopPolicy.TimeoutMs !== undefined) {
      policy.Timeout = Math.trunc(options.LoopPolicy.TimeoutMs * 1_000_000)
    }
    payload.LoopPolicy = policy
  }
  return payload
}

export class PluginAPI implements PublicAPI {
  hotkeyCallbacks = new Map<string, (ctx: Context, event: HotkeyEvent) => void | Promise<void>>()
  /** Subscribe once; Core owns bindings declared by settings. */
  async OnHotkey(ctx: Context, option: OnHotkeyOption): Promise<OnHotkeyResult> {
    if (typeof option.Callback !== "function") return { Success: false, ErrMsg: "hotkey callback is required" }
    const callbackID = crypto.randomUUID()
    this.hotkeyCallbacks.set(callbackID, option.Callback)
    try {
      const result = (await this.invokeMethod(ctx, "OnHotkey", { option: JSON.stringify({ CallbackID: callbackID }) })) as OnHotkeyResult
      if (!result.Success) this.hotkeyCallbacks.delete(callbackID)
      return result
    } catch (error) {
      this.hotkeyCallbacks.delete(callbackID)
      throw error
    }
  }
  windowCallbacks = new Map<string, WindowProxy>()
  httpRequestCallbacks = new Map<string, (ctx: Context, event: HttpRequestEvent) => boolean | void | Promise<boolean | void>>()
  speechCallbacks = new Map<string, (ctx: Context, event: SpeechEvent) => void | Promise<void>>()
  releaseHotkeys(): void {
    this.hotkeyCallbacks.clear()
  }
  releaseWindows(): void {
    this.windowCallbacks.forEach(w => w.release())
    this.windowCallbacks.clear()
  }
  releaseStreamCallbacks(): void {
    this.httpRequestCallbacks.clear()
    this.speechCallbacks.clear()
  }
  /** Register the callback before Core can finish loading the native document. */
  async CreateWindow(ctx: Context, option: CreateWindowOption): Promise<CreateWindowResult> {
    const callbackID = crypto.randomUUID()
    const binding = (option as CreateWindowOption & { [key: symbol]: { bind: (ctx: Context, window: WindowProxy) => void; release: () => void } | undefined })[Symbol.for("wox.window.binding")]
    const window = new WindowProxy(this.invokeMethod.bind(this), option.OnEvent, () => binding?.release())
    this.windowCallbacks.set(callbackID, window)
    try {
      const result = (await this.invokeMethod(ctx, "CreateWindow", { option: JSON.stringify({ ...option, OnEvent: undefined, CallbackID: callbackID }) })) as CreateWindowResult
      if (!result.Success) {
        window.release()
        this.windowCallbacks.delete(callbackID)
        return result
      }
      window.ID = result.WindowID!
      binding?.bind(ctx, window)
      return { ...result, Window: window }
    } catch (error) {
      window.release()
      this.windowCallbacks.delete(callbackID)
      throw error
    }
  }
  toastCallbacks = new Map<string, NonNullable<ShowToastMsgOption["Action"]>["Action"]>()
  pluginId: string
  pluginName: string
  settingChangeCallbacks: Map<string, (ctx: Context, key: string, value: string) => void>
  getDynamicSettingCallbacks: Map<string, (ctx: Context, key: string) => PluginSettingDefinitionItem>
  deepLinkCallbacks: Map<string, (ctx: Context, params: MapString) => void>
  unloadCallbacks: Map<string, (ctx: Context) => Promise<void>>
  enterPluginQueryCallbacks: Map<string, (ctx: Context) => Promise<void> | void>
  leavePluginQueryCallbacks: Map<string, (ctx: Context) => Promise<void> | void>
  dragOutCallbacks: Map<string, (ctx: Context, event: DragOutEvent) => Promise<void> | void>
  llmStreamCallbacks: Map<string, AI.ChatStreamFunc>
  mruRestoreCallbacks: Map<string, (ctx: Context, mruData: MRUData) => Promise<Result | null>>
  registeredResultActions = new Map<string, Pick<RegisterResultActionOption, "Handler" | "OnSubmit">>()
  private resultActionIds = new Map<string, string>()
  private resultActionMutation = Promise.resolve()
  pluginToolCallbacks: Map<string, PluginToolHandler>
  pluginToolCallbackIds: Map<string, string>
  pluginToolCalls = new Set<Promise<unknown>>()
  pluginToolsStopping = false

  constructor(
    _ws: HostConnection,
    pluginId: string,
    pluginName: string,
    readonly resultActions = new ResultActions()
  ) {
    this.pluginId = pluginId
    this.pluginName = pluginName
    this.settingChangeCallbacks = new Map<string, (ctx: Context, key: string, value: string) => void>()
    this.getDynamicSettingCallbacks = new Map<string, (ctx: Context, key: string) => PluginSettingDefinitionItem>()
    this.deepLinkCallbacks = new Map<string, (ctx: Context, params: MapString) => void>()
    this.unloadCallbacks = new Map<string, (ctx: Context) => Promise<void>>()
    this.enterPluginQueryCallbacks = new Map<string, (ctx: Context) => Promise<void> | void>()
    this.leavePluginQueryCallbacks = new Map<string, (ctx: Context) => Promise<void> | void>()
    this.dragOutCallbacks = new Map<string, (ctx: Context, event: DragOutEvent) => Promise<void> | void>()
    this.llmStreamCallbacks = new Map<string, AI.ChatStreamFunc>()
    this.mruRestoreCallbacks = new Map<string, (ctx: Context, mruData: MRUData) => Promise<Result | null>>()
    this.pluginToolCallbacks = new Map<string, PluginToolHandler>()
    this.pluginToolCallbackIds = new Map<string, string>()
  }

  async invokeMethod(ctx: Context, method: string, params: { [key: string]: string }): Promise<unknown> {
    const requestId = crypto.randomUUID()
    const traceId = ctx.Get("traceId") || crypto.randomUUID()

    if (method !== "Log") {
      logger.info(ctx, `start invoke method to Wox: ${method}, id: ${requestId}`)
    }

    const ws = currentConnection
    if (ws === undefined || !ws.connected) {
      throw new Error("host IPC is not connected")
    }

    const deferred = new Deferred<unknown>()
    waitingForResponse[requestId] = deferred
    ws.send(
      JSON.stringify({
        TraceId: traceId,
        SessionId: ctx.Values.SessionId,
        QueryId: ctx.Values.QueryId,
        Id: requestId,
        Method: method,
        Type: PluginJsonRpcTypeRequest,
        Params: params,
        PluginId: this.pluginId,
        PluginName: this.pluginName
      } as PluginJsonRpcRequest),
      (error?: Error) => {
        if (!error || waitingForResponse[requestId] !== deferred) {
          return
        }
        delete waitingForResponse[requestId]
        deferred.reject(error)
      }
    )

    return await deferred.promise
  }

  async ChangeQuery(ctx: Context, query: ChangeQueryParam): Promise<void> {
    if (query.QueryType !== "input" && query.QueryType !== "selection") throw new Error("ChangeQuery requires QueryType")
    if (query.QueryType === "input" && typeof query.QueryText !== "string") throw new Error("ChangeQuery input requires complete QueryText")
    if (query.QueryType === "selection" && !query.QuerySelection) throw new Error("ChangeQuery selection requires QuerySelection")
    await this.invokeMethod(ctx, "ChangeQuery", {
      queryType: query.QueryType,
      queryHint: JSON.stringify(query.QueryHint ?? null),
      queryText: query.QueryText === undefined ? "" : query.QueryText,
      querySelection: JSON.stringify(query.QuerySelection),
      queryContextData: JSON.stringify(query.ContextData ?? {})
    })
  }

  async HideApp(ctx: Context): Promise<void> {
    await this.invokeMethod(ctx, "HideApp", {})
  }

  async Log(ctx: Context, level: "Info" | "Error" | "Debug" | "Warning", msg: string): Promise<void> {
    await this.invokeMethod(ctx, "Log", { msg, level })
  }

  async ShowApp(ctx: Context): Promise<void> {
    await this.invokeMethod(ctx, "ShowApp", {})
  }

  async IsVisible(ctx: Context): Promise<boolean> {
    return (await this.invokeMethod(ctx, "IsVisible", {})) as boolean
  }

  async Notify(ctx: Context, message: string): Promise<void> {
    await this.invokeMethod(ctx, "Notify", { message })
  }

  async Confirm(ctx: Context, option: ConfirmOption): Promise<ConfirmResult> {
    return (await this.invokeMethod(ctx, "Confirm", { option: JSON.stringify(option) })) as ConfirmResult
  }

  async ShowToastMsg(ctx: Context, option: ShowToastMsgOption): Promise<ShowToastMsgResult> {
    if (option.Action && typeof option.Action.Action !== "function") return { Success: false, ErrMsg: "action callback is required" }
    const callbackId = option.Action ? crypto.randomUUID() : ""
    if (option.Action) this.toastCallbacks.set(callbackId, option.Action.Action)
    try {
      const result = (await this.invokeMethod(ctx, "ShowToastMsg", {
        option: JSON.stringify({ ...option, Action: option.Action && { Name: option.Action.Name, ContextData: option.Action.ContextData, CallbackId: callbackId } })
      })) as ShowToastMsgResult
      if (!result.Success) this.toastCallbacks.delete(callbackId)
      return result
    } catch (error) {
      this.toastCallbacks.delete(callbackId)
      throw error
    }
  }

  async MarkAttentionRead(ctx: Context, option: MarkAttentionReadOption): Promise<MarkAttentionReadResult> {
    return (await this.invokeMethod(ctx, "MarkAttentionRead", { option: JSON.stringify(option) })) as MarkAttentionReadResult
  }

  async PushAttention(ctx: Context, request: PushAttentionRequest): Promise<void> {
    await this.invokeMethod(ctx, "PushAttention", { request: JSON.stringify(request) })
  }

  async ShowToolbarMsg(ctx: Context, msg: unknown): Promise<void> {
    const pluginInstance = pluginInstances.get(this.pluginId)
    let snapshotId = ""
    let wireMsg = msg
    if (pluginInstance && msg && typeof msg === "object") {
      const maybeMsg = msg as { Actions?: Array<{ Id?: string; Action?: unknown }> }
      const callbacks = new Map<string, (ctx: Context, actionContext: { ToolbarMsgId: string; ToolbarMsgActionId: string; ContextData: MapString }) => Promise<void> | void>()
      const actions = (maybeMsg.Actions ?? []).map(action => {
        if (!action.Id) {
          action.Id = crypto.randomUUID()
        }
        if (typeof action.Action === "function") {
          callbacks.set(action.Id, action.Action as (ctx: Context, actionContext: { ToolbarMsgId: string; ToolbarMsgActionId: string; ContextData: MapString }) => Promise<void> | void)
        }
        return action
      })
      if (actions.length > 0) {
        snapshotId = crypto.randomUUID()
        pluginInstance.ToolbarMsgActions.set(snapshotId, callbacks)
      }
      wireMsg = { ...maybeMsg, Actions: actions, HostSnapshotId: snapshotId }
    }
    try {
      await this.invokeMethod(ctx, "ShowToolbarMsg", { msg: JSON.stringify(wireMsg), managedToolbar: "true" })
    } catch (error) {
      if (snapshotId) pluginInstance?.ToolbarMsgActions.delete(snapshotId)
      throw error
    }
  }

  async ClearToolbarMsg(ctx: Context, toolbarMsgId: string): Promise<void> {
    await this.invokeMethod(ctx, "ClearToolbarMsg", { toolbarMsgId })
  }

  async GetTranslation(ctx: Context, key: string): Promise<string> {
    return (await this.invokeMethod(ctx, "GetTranslation", { key })) as string
  }

  async GetSetting(ctx: Context, key: string): Promise<string> {
    return (await this.invokeMethod(ctx, "GetSetting", { key })) as string
  }

  async SaveSetting(ctx: Context, key: string, value: string, isPlatformSpecific: boolean): Promise<void> {
    await this.invokeMethod(ctx, "SaveSetting", { key, value, isPlatformSpecific: isPlatformSpecific.toString() })
  }

  async ListSettings(ctx: Context, option: ListSettingsOption): Promise<ListSettingsResult> {
    return (await this.invokeMethod(ctx, "ListSettings", { option: JSON.stringify(option) })) as ListSettingsResult
  }

  async SetSettings(ctx: Context, option: SetSettingsOption): Promise<SetSettingsResult> {
    return (await this.invokeMethod(ctx, "SetSettings", { option: JSON.stringify(option) })) as SetSettingsResult
  }

  async MatchStrings(ctx: Context, option: MatchStringsOption): Promise<MatchStringsResult> {
    return (await this.invokeMethod(ctx, "MatchStrings", { option: JSON.stringify(option) })) as MatchStringsResult
  }

  async GetDataFolder(ctx: Context, option: GetDataFolderOption): Promise<GetDataFolderResult> {
    return (await this.invokeMethod(ctx, "GetDataFolder", { option: JSON.stringify(option) })) as GetDataFolderResult
  }

  async ReadDataFile(ctx: Context, option: ReadDataFileOption): Promise<ReadDataFileResult> {
    return (await this.invokeMethod(ctx, "ReadDataFile", { option: JSON.stringify(option) })) as ReadDataFileResult
  }

  async WriteDataFile(ctx: Context, option: WriteDataFileOption): Promise<WriteDataFileResult> {
    return (await this.invokeMethod(ctx, "WriteDataFile", { option: JSON.stringify(option) })) as WriteDataFileResult
  }

  async DeleteDataFile(ctx: Context, option: DeleteDataFileOption): Promise<DeleteDataFileResult> {
    return (await this.invokeMethod(ctx, "DeleteDataFile", { option: JSON.stringify(option) })) as DeleteDataFileResult
  }

  async ListDataFiles(ctx: Context, option: ListDataFilesOption): Promise<ListDataFilesResult> {
    return (await this.invokeMethod(ctx, "ListDataFiles", { option: JSON.stringify(option) })) as ListDataFilesResult
  }

  async CopyFileToData(ctx: Context, option: CopyFileToDataOption): Promise<CopyFileToDataResult> {
    return (await this.invokeMethod(ctx, "CopyFileToData", { option: JSON.stringify(option) })) as CopyFileToDataResult
  }

  async EnsureDataFile(ctx: Context, option: EnsureDataFileOption): Promise<EnsureDataFileResult> {
    return (await this.invokeMethod(ctx, "EnsureDataFile", { option: JSON.stringify(option) })) as EnsureDataFileResult
  }

  async SyncDataFile(ctx: Context, option: SyncDataFileOption): Promise<SyncDataFileResult> {
    return (await this.invokeMethod(ctx, "SyncDataFile", { option: JSON.stringify(option) })) as SyncDataFileResult
  }

  async OpenDataFile(ctx: Context, option: OpenDataFileOption): Promise<OpenDataFileResult> {
    return (await this.invokeMethod(ctx, "OpenDataFile", { option: JSON.stringify(option) })) as OpenDataFileResult
  }

  async SetSetting(ctx: Context, option: SetSettingOption): Promise<SetSettingResult> {
    return (await this.invokeMethod(ctx, "SetSetting", { option: JSON.stringify(option) })) as SetSettingResult
  }

  async OnSettingChanged(ctx: Context, callback: (ctx: Context, key: string, value: string) => void): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.settingChangeCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnPluginSettingChanged", { callbackId })
  }

  private pageFactories = new Map<string, RegisterSettingPageOption["OnOpen"]>()
  private pages = new Map<string, { page?: SettingPage; sequence: number }>()

  /** Keep registration and document lifetimes separate across repeated visits. */
  async RegisterSettingPage(ctx: Context, option: RegisterSettingPageOption): Promise<RegisterSettingPageResult> {
    if (this.pageFactories.has(option.Key)) return { Success: false, ErrMsg: "Duplicate setting page" }
    this.pageFactories.set(option.Key, option.OnOpen)
    try {
      const result = await this.invokeMethod(ctx, "RegisterSettingPage", { option: JSON.stringify({ Key: option.Key }) }) as RegisterSettingPageResult
      if (!result.Success) this.pageFactories.delete(option.Key)
      return result
    } catch (error) {
      this.pageFactories.delete(option.Key)
      throw error
    }
  }

  async UnregisterSettingPage(ctx: Context, option: UnregisterSettingPageOption): Promise<UnregisterSettingPageResult> {
    const result = await this.invokeMethod(ctx, "UnregisterSettingPage", { option: JSON.stringify(option) }) as UnregisterSettingPageResult
    if (result.Success) this.pageFactories.delete(option.Key)
    return result
  }

  /** Dispose late opens if the user navigates away during an async factory. */
  async settingPageMessage(ctx: Context, method: string, event: WoxViewEventData & { DocumentID: string; Sequence: number }) {
    const id = event.DocumentID
    if (method === "openSettingPage") {
      const factory = this.pageFactories.get(event.Key)
      if (!factory) throw new Error("Unknown setting page")
      const entry: { page?: SettingPage; sequence: number } = { sequence: 1 }
      this.pages.set(id, entry)
      try {
        const { Page: definition } = await factory(ctx, event)
        const page = "render" in definition ? createWoxView(definition).asSettingPage(definition) : definition
        if (this.pages.get(id) !== entry) {
          page.dispose()
          return
        }
        entry.page = page
        return { Data: page.data }
      } catch (error) {
        this.pages.delete(id)
        throw error
      }
    }
    const entry = this.pages.get(id)
    if (method === "releaseSettingPage") {
      this.pages.delete(id)
      entry?.page?.dispose()
    } else if (method === "settingPageReady") {
      entry?.page?.mount(async data => {
        const option = { DocumentID: id, Sequence: entry.sequence + 1, Data: data }
        const result = await this.invokeMethod(ctx, "UpdateSettingPage", { option: JSON.stringify(option) }) as { Success: boolean }
        if (result.Success) entry.sequence = option.Sequence
        return result.Success
      })
    } else if (entry?.page && event.Sequence >= entry.sequence) {
      await entry.page.dispatch(event)
    }
    return undefined
  }

  releaseSettingPages() {
    this.pages.forEach(entry => entry.page?.dispose())
    this.pages.clear()
    this.pageFactories.clear()
  }

  async OnGetDynamicSetting(ctx: Context, callback: (ctx: Context, key: string) => PluginSettingDefinitionItem): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.getDynamicSettingCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnGetDynamicSetting", { callbackId })
  }

  async OnDeepLink(ctx: Context, callback: (ctx: Context, params: MapString) => void): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.deepLinkCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnDeepLink", { callbackId })
  }

  async OnUnload(ctx: Context, callback: (ctx: Context) => Promise<void>): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.unloadCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnUnload", { callbackId })
  }

  async OnEnterPluginQuery(ctx: Context, callback: (ctx: Context) => Promise<void> | void): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.enterPluginQueryCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnEnterPluginQuery", { callbackId })
  }

  async OnLeavePluginQuery(ctx: Context, callback: (ctx: Context) => Promise<void> | void): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.leavePluginQueryCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnLeavePluginQuery", { callbackId })
  }

  async OnDragOut(ctx: Context, option: DragOutListenOption): Promise<DragOutListenResult> {
    if (!option?.Callback) {
      return { Success: false }
    }
    const callbackId = crypto.randomUUID()
    this.dragOutCallbacks.set(callbackId, option.Callback)
    return (await this.invokeMethod(ctx, "OnDragOut", { callbackId })) as DragOutListenResult
  }

  async RegisterQueryCommands(ctx: Context, commands: MetadataCommand[]): Promise<void> {
    await this.invokeMethod(ctx, "RegisterQueryCommands", { commands: JSON.stringify(commands) })
  }

  async GetTriggerKeywords(ctx: Context, option: GetTriggerKeywordsOption): Promise<GetTriggerKeywordsResult> {
    return (await this.invokeMethod(ctx, "GetTriggerKeywords", { option: JSON.stringify(option) })) as GetTriggerKeywordsResult
  }

  async GetPluginInfo(ctx: Context, option: GetPluginInfoOption): Promise<GetPluginInfoResult> {
    return (await this.invokeMethod(ctx, "GetPluginInfo", { option: JSON.stringify(option) })) as GetPluginInfoResult
  }

  async AcquireKeepAlive(ctx: Context, option: AcquireKeepAliveOption): Promise<AcquireKeepAliveResult> {
    return (await this.invokeMethod(ctx, "AcquireKeepAlive", { option: JSON.stringify(option) })) as AcquireKeepAliveResult
  }

  async ReleaseKeepAlive(ctx: Context, option: ReleaseKeepAliveOption): Promise<ReleaseKeepAliveResult> {
    return (await this.invokeMethod(ctx, "ReleaseKeepAlive", { option: JSON.stringify(option) })) as ReleaseKeepAliveResult
  }

  async RegisterTriggerKeyword(ctx: Context, option: RegisterTriggerKeywordOption): Promise<RegisterTriggerKeywordResult> {
    return (await this.invokeMethod(ctx, "RegisterTriggerKeyword", { option: JSON.stringify(option) })) as RegisterTriggerKeywordResult
  }

  async UnregisterTriggerKeyword(ctx: Context, option: UnregisterTriggerKeywordOption): Promise<UnregisterTriggerKeywordResult> {
    return (await this.invokeMethod(ctx, "UnregisterTriggerKeyword", { option: JSON.stringify(option) })) as UnregisterTriggerKeywordResult
  }

  // Serialize registry changes so late acknowledgements cannot discard a newer callback.
  private mutateResultActions<T>(change: () => Promise<T>): Promise<T> {
    const pending = this.resultActionMutation.then(change)
    this.resultActionMutation = pending.then(
      () => {},
      () => {}
    )
    return pending
  }

  RegisterResultAction(ctx: Context, option: RegisterResultActionOption): Promise<RegisterResultActionResult> {
    return this.mutateResultActions(async () => {
      const callback = option.Action.Type === "form" ? option.OnSubmit : option.Handler
      if (typeof callback !== "function" || this.pluginToolsStopping) return { Success: false, ErrMsg: "Result action callback unavailable" }
      const token = crypto.randomUUID()
      const actionId = option.Action.Id
      this.registeredResultActions.set(token, { Handler: option.Handler, OnSubmit: option.OnSubmit })
      try {
        const result = (await this.invokeMethod(ctx, "RegisterResultAction", {
          option: JSON.stringify({ Action: option.Action, CallbackId: token })
        })) as RegisterResultActionResult
        if (result.Success && !this.pluginToolsStopping) {
          this.removeResultAction(actionId)
          this.resultActionIds.set(actionId, token)
        } else {
          this.registeredResultActions.delete(token)
        }
        return result
      } catch (error) {
        this.registeredResultActions.delete(token)
        throw error
      }
    })
  }

  UnregisterResultAction(ctx: Context, option: UnregisterResultActionOption): Promise<UnregisterResultActionResult> {
    return this.mutateResultActions(async () => {
      const actionId = option.Id
      const result = (await this.invokeMethod(ctx, "UnregisterResultAction", { option: JSON.stringify({ Id: actionId }) })) as UnregisterResultActionResult
      if (result.Success) this.removeResultAction(actionId)
      return result
    })
  }

  private removeResultAction(id: string): void {
    const token = this.resultActionIds.get(id)
    if (token) this.registeredResultActions.delete(token)
    this.resultActionIds.delete(id)
  }

  releaseResultActions(): void {
    this.registeredResultActions.clear()
    this.resultActionIds.clear()
  }

  async RegisterPluginTool(ctx: Context, option: RegisterPluginToolOption): Promise<RegisterPluginToolResult> {
    const callbackId = crypto.randomUUID()
    this.pluginToolCallbacks.set(callbackId, option.Handler)
    try {
      const result = (await this.invokeMethod(ctx, "RegisterPluginTool", {
        option: JSON.stringify({ Tool: option.Tool, CallbackId: callbackId })
      })) as RegisterPluginToolResult
      if (result?.Error) {
        this.dropPluginToolCallback(option.Tool.Name, callbackId)
      } else {
        this.pluginToolCallbackIds.set(option.Tool.Name, callbackId)
      }
      return result
    } catch (error) {
      this.dropPluginToolCallback(option.Tool.Name, callbackId)
      throw error
    }
  }

  async UnregisterPluginTool(ctx: Context, option: UnregisterPluginToolOption): Promise<UnregisterPluginToolResult> {
    const result = (await this.invokeMethod(ctx, "UnregisterPluginTool", { option: JSON.stringify(option) })) as UnregisterPluginToolResult
    const callbackId = this.pluginToolCallbackIds.get(option.Name)
    if (!result?.Error && callbackId) {
      this.dropPluginToolCallback(option.Name, callbackId)
    }
    return result
  }

  async ListPluginTools(ctx: Context, option: ListPluginToolsOption): Promise<ListPluginToolsResult> {
    return (await this.invokeMethod(ctx, "ListPluginTools", { option: JSON.stringify(option ?? {}) })) as ListPluginToolsResult
  }

  async InvokePluginTool(ctx: Context, option: InvokePluginToolOption): Promise<InvokePluginToolResult> {
    return (await this.invokeMethod(ctx, "InvokePluginTool", {
      option: JSON.stringify(option),
      PluginToolCallId: ctx.Get("PluginToolCallId") ?? ""
    })) as InvokePluginToolResult
  }

  dropPluginToolCallback(name: string, callbackId: string): void {
    this.pluginToolCallbacks.delete(callbackId)
    if (this.pluginToolCallbackIds.get(name) === callbackId) {
      this.pluginToolCallbackIds.delete(name)
    }
  }

  // Core may stop waiting before JavaScript finishes; drain actual work before releasing plugin resources.
  async stopPluginTools(): Promise<void> {
    this.pluginToolsStopping = true
    await Promise.allSettled(Array.from(this.pluginToolCalls))
  }

  async AIChatStream(ctx: Context, model: AI.AIModel, conversations: AI.Conversation[], options: AI.ChatOptions, callback: AI.ChatStreamFunc): Promise<void> {
    if (model == null || !model.Provider || !model.Name) {
      throw new Error("AIChatStream requires a model with Provider and Name")
    }
    if (typeof callback !== "function") {
      throw new Error("AIChatStream(ctx, model, conversations, options, callback) requires options and a callback. Pass {} when no chat options are needed.")
    }
    const callbackId = crypto.randomUUID()
    this.llmStreamCallbacks.set(callbackId, callback)
    try {
      await this.invokeMethod(ctx, "AIChatStream", {
        callbackId,
        model: JSON.stringify({
          Name: model.Name,
          Provider: model.Provider,
          ProviderAlias: model.ProviderAlias ?? ""
        }),
        conversations: JSON.stringify((conversations ?? []).map(aiConversationPayload)),
        options: JSON.stringify(aiChatOptionsPayload(options))
      })
    } catch (error) {
      // A failed request may never receive a terminal stream event.
      this.llmStreamCallbacks.delete(callbackId)
      throw error
    }
  }

  async OnMRURestore(ctx: Context, callback: (ctx: Context, mruData: MRUData) => Promise<Result | null>): Promise<void> {
    const callbackId = crypto.randomUUID()
    this.mruRestoreCallbacks.set(callbackId, callback)
    await this.invokeMethod(ctx, "OnMRURestore", { callbackId })
  }

  async GetUpdatableResult(ctx: Context, resultId: string): Promise<UpdatableResult | null> {
    const response = await this.invokeMethod(ctx, "GetUpdatableResult", { resultId })
    if (response === null || response === undefined) {
      return null
    }

    // Parse the response into UpdatableResult
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const responseData = (typeof response === "string" ? JSON.parse(response) : response) as any
    const updatableResult: UpdatableResult = { Id: resultId }

    if (responseData.Title !== undefined) {
      updatableResult.Title = responseData.Title
    }
    if (responseData.SubTitle !== undefined) {
      updatableResult.SubTitle = responseData.SubTitle
    }
    if (responseData.Icon !== undefined) {
      updatableResult.Icon = responseData.Icon
    }
    if (responseData.Tails !== undefined) {
      updatableResult.Tails = responseData.Tails
    }
    if (responseData.Payloads !== undefined) {
      updatableResult.Payloads = responseData.Payloads
    }
    if (responseData.Preview !== undefined) {
      updatableResult.Preview = responseData.Preview
    }
    if (responseData.Actions !== undefined) {
      const callbacks = this.resultActions.forContext(ctx, resultId)?.results.get(resultId)
      updatableResult.Actions = responseData.Actions.map((action: ResultAction) => {
        const cached = callbacks?.get(action.Id ?? "")
        return action.Type === "form" ? { ...action, OnSubmit: cached?.Type === "form" ? cached.OnSubmit : undefined } : { ...action, Action: cached?.Type !== "form" ? cached?.Action : undefined }
      })
    }

    return updatableResult
  }

  async UpdateResult(ctx: Context, result: UpdatableResult): Promise<boolean> {
    const callbacks = this.resultActions.forContext(ctx, result.Id)
    const previousPreview = callbacks?.previews.get(result.Id)
    const changingPreview = result.Preview !== undefined && previousPreview?.id !== result.Preview?.WoxViewID
    if (callbacks) {
      callbacks.cache(result, true, ctx, this, changingPreview)
    } else if (result.Actions?.length) {
      logger.warn(ctx, `UpdateResult could not cache actions: query scope is missing, ambiguous or released; preserve the original query Context (SessionId/QueryId)`)
    }

    const stagedPreview = callbacks?.previews.get(result.Id)
    let accepted = false
    try {
      accepted = (await this.invokeMethod(ctx, "UpdateResult", { result: JSON.stringify(result) })) === true
      return accepted
    } finally {
      if (changingPreview && callbacks) {
        if (accepted || callbacks.previews.get(result.Id) !== stagedPreview || !callbacks.active) {
          previousPreview?.binding?.release()
        } else {
          stagedPreview?.binding?.release()
          if (previousPreview) callbacks.previews.set(result.Id, previousPreview)
          else callbacks.previews.delete(result.Id)
        }
      }
    }
  }

  async UpdatePluginPreview(ctx: Context, option: { Preview: WoxPreview }): Promise<{ Success: boolean }> {
    return ((await this.invokeMethod(ctx, "UpdatePluginPreview", { option: JSON.stringify(option) })) as { Success: boolean }) ?? { Success: false }
  }

  async UpdatePluginPreviewData(ctx: Context, option: UpdatePluginPreviewDataOption): Promise<UpdatePluginPreviewDataResult> {
    return ((await this.invokeMethod(ctx, "UpdatePluginPreviewData", { option: JSON.stringify(option) })) as UpdatePluginPreviewDataResult) ?? { Success: false }
  }

  async RemoveResult(ctx: Context, option: RemoveResultOption): Promise<RemoveResultResult> {
    const response = (await this.invokeMethod(ctx, "RemoveResult", { option: JSON.stringify(option) })) as RemoveResultResult | null
    if (response?.Success) {
      const bucket = this.resultActions.forContext(ctx, option.ResultId)
      bucket?.previews.get(option.ResultId)?.binding?.release()
      bucket?.previews.delete(option.ResultId)
      bucket?.results.delete(option.ResultId)
    }
    return response ?? { Success: false }
  }

  async PushResults(ctx: Context, query: Query, results: Result[]): Promise<boolean> {
    const callbacks = this.resultActions.find(query.SessionId ?? "", query.Id, "")
    for (const result of results) callbacks?.cache(result, false, ctx, this)

    const response = await this.invokeMethod(ctx, "PushResults", {
      query: JSON.stringify(query),
      results: JSON.stringify(results)
    })
    return response === true
  }

  async RefreshQuery(ctx: Context, param: RefreshQueryParam): Promise<void> {
    const params: { [key: string]: string } = {
      preserveSelectedIndex: param.PreserveSelectedIndex.toString()
    }
    if (param.SelectedResultId) {
      params.selectedResultId = param.SelectedResultId
    }
    await this.invokeMethod(ctx, "RefreshQuery", params)
  }

  async Copy(ctx: Context, params: CopyParams): Promise<void> {
    await this.invokeMethod(ctx, "Copy", {
      type: params.type,
      text: params.text,
      woxImage: params.woxImage ? JSON.stringify(params.woxImage) : ""
    })
  }

  async Paste(ctx: Context, option: PasteOption): Promise<PasteResult> {
    return (await this.invokeMethod(ctx, "Paste", { option: JSON.stringify(option) })) as PasteResult
  }

  async Screenshot(ctx: Context, option: ScreenshotOption): Promise<ScreenshotResult> {
    // Keep screenshot options as one JSON payload so the host/core boundary can
    // add fields later without changing the RPC method's parameter list.
    return (await this.invokeMethod(ctx, "Screenshot", {
      option: JSON.stringify(option)
    })) as ScreenshotResult
  }

  async GetCacheFolder(ctx: Context): Promise<string> {
    return (await this.invokeMethod(ctx, "GetCacheFolder", {})) as string
  }

  async GetThemeColors(ctx: Context, option: GetThemeColorsOption = {}): Promise<GetThemeColorsResult> {
    return (await this.invokeMethod(ctx, "GetThemeColors", {
      option: JSON.stringify(option ?? {})
    })) as GetThemeColorsResult
  }

  async GetOSPermissionStatus(ctx: Context, option: OSPermissionOption): Promise<OSPermissionResult> {
    return (await this.invokeMethod(ctx, "GetOSPermissionStatus", { option: JSON.stringify(option) })) as OSPermissionResult
  }

  async RequestOSPermission(ctx: Context, option: OSPermissionOption): Promise<OSPermissionResult> {
    return (await this.invokeMethod(ctx, "RequestOSPermission", { option: JSON.stringify(option) })) as OSPermissionResult
  }

  async ReadFile(ctx: Context, option: ReadFileOption): Promise<ReadFileResult> {
    return (await this.invokeMethod(ctx, "ReadFile", { option: JSON.stringify(option) })) as ReadFileResult
  }

  async StartHttpRequest(ctx: Context, option: StartHttpRequestOption): Promise<StartHttpRequestResult> {
    const callbackId = typeof option.OnEvent === "function" ? crypto.randomUUID() : ""
    if (callbackId && option.OnEvent) {
      this.httpRequestCallbacks.set(callbackId, option.OnEvent)
    }
    try {
      const result = (await this.invokeMethod(ctx, "StartHttpRequest", {
        option: JSON.stringify({ ...option, OnEvent: undefined }),
        callbackId
      })) as StartHttpRequestResult
      if (callbackId && (!result.Success || result.AlreadyRunning)) {
        this.httpRequestCallbacks.delete(callbackId)
      }
      return result
    } catch (error) {
      if (callbackId) this.httpRequestCallbacks.delete(callbackId)
      throw error
    }
  }

  async CancelHttpRequest(ctx: Context, option: CancelHttpRequestOption): Promise<CancelHttpRequestResult> {
    return (await this.invokeMethod(ctx, "CancelHttpRequest", { option: JSON.stringify(option) })) as CancelHttpRequestResult
  }

  async GetHttpRequestStatus(ctx: Context, option: GetHttpRequestStatusOption): Promise<GetHttpRequestStatusResult> {
    return (await this.invokeMethod(ctx, "GetHttpRequestStatus", { option: JSON.stringify(option) })) as GetHttpRequestStatusResult
  }

  async GetClipboardRevision(ctx: Context, option: GetClipboardRevisionOption = {}): Promise<GetClipboardRevisionResult> {
    return (await this.invokeMethod(ctx, "GetClipboardRevision", { option: JSON.stringify(option ?? {}) })) as GetClipboardRevisionResult
  }

  async CopyIfUnchanged(ctx: Context, option: CopyIfUnchangedOption): Promise<CopyIfUnchangedResult> {
    return (await this.invokeMethod(ctx, "CopyIfUnchanged", { option: JSON.stringify(option) })) as CopyIfUnchangedResult
  }

  async SpeakText(ctx: Context, option: SpeakTextOption): Promise<SpeakTextResult> {
    const callbackId = typeof option.OnEvent === "function" ? crypto.randomUUID() : ""
    if (callbackId && option.OnEvent) {
      this.speechCallbacks.set(callbackId, option.OnEvent)
    }
    try {
      const result = (await this.invokeMethod(ctx, "SpeakText", {
        option: JSON.stringify({ ...option, OnEvent: undefined }),
        callbackId
      })) as SpeakTextResult
      if (callbackId && !result.Success) {
        this.speechCallbacks.delete(callbackId)
      }
      return result
    } catch (error) {
      if (callbackId) this.speechCallbacks.delete(callbackId)
      throw error
    }
  }

  async StopSpeech(ctx: Context, option: StopSpeechOption = {}): Promise<StopSpeechResult> {
    return (await this.invokeMethod(ctx, "StopSpeech", { option: JSON.stringify(option ?? {}) })) as StopSpeechResult
  }

  async ListSpeechVoices(ctx: Context, option: ListSpeechVoicesOption = {}): Promise<ListSpeechVoicesResult> {
    return (await this.invokeMethod(ctx, "ListSpeechVoices", { option: JSON.stringify(option ?? {}) })) as ListSpeechVoicesResult
  }
}

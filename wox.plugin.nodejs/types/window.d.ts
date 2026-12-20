import type { Context } from "./index.js"

export type WindowContentType = "woxview"
export type WindowPresentation = "overlay" | "window"
export type WindowEventType = "ready" | "error" | "closed" | "woxview_event" | "theme_changed"
/** Payload of a document-scoped theme_changed event; colors resolve locally without this callback. */
export interface WindowThemeChangedData {
  Dark: boolean
}
export type WindowAnchor = "top-left" | "top-center" | "top-right" | "left-center" | "center" | "right-center" | "bottom-left" | "bottom-center" | "bottom-right" | "cursor"
/** Serialized WoxView tree (JSON). */
export interface WindowContent {
  Type: WindowContentType
  Data: string
}
export interface WindowBounds {
  X: number
  Y: number
  Width: number
  Height: number
  DisplayID?: string
}
export interface WindowGetBoundsOption {}
export interface WindowGetBoundsResult extends WindowResult {
  RestoreBounds?: WindowBounds
  Bounds?: WindowBounds
}
export interface WindowSaveFileOption {
  Title?: string
  DefaultFileName?: string
  Extension?: string
}
export interface WindowSaveFileResult extends WindowResult {
  Path?: string
  Cancelled?: boolean
}
/** Dimensions and offsets are logical units. Omitted options retain defaults. */
export interface WindowOptions {
  Maximized?: boolean
  Bounds?: WindowBounds
  Title?: string
  Presentation?: WindowPresentation
  MinWidth?: number
  MinHeight?: number
  Width?: number
  Height?: number
  Anchor?: WindowAnchor
  OffsetX?: number
  OffsetY?: number
  Topmost?: boolean
  Focusable?: boolean
  Resizable?: boolean
  Movable?: boolean
  Closable?: boolean
  /** Hide Wox's window controls and drag strip. */
  HideChrome?: boolean
  /** Drag from non-interactive content after pointer movement. Requires Movable. */
  DragContent?: boolean
  /** Leave the window background transparent; input still uses the window bounds. */
  Transparent?: boolean
  /** On Windows, pass pointer input through fully transparent pixels. Requires Transparent. */
  PassThroughTransparent?: boolean
  /** Automatically close the window when it loses focus after being focused. */
  CloseOnBlur?: boolean
}
export interface WindowEvent {
  Type: WindowEventType
  WindowID: string
  DocumentID?: string
  /** woxview_event: Handler, Args and Key. theme_changed: WindowThemeChangedData. closed: optional Bounds and Editors array of final {Key, Markdown, Document} snapshots. */
  Data?: unknown
  ErrMsg?: string
}
export interface WindowResult {
  Success: boolean
  ErrMsg?: string
}
export interface CreateWindowOption {
  Content: WindowContent
  Window?: WindowOptions
  OnEvent?: (ctx: Context, event: WindowEvent) => void | Promise<void>
}
export interface CreateWindowResult extends WindowResult {
  Window?: PluginWindow
  WindowID?: string
}
export interface WindowShowOption {
  Activate?: boolean
}
export interface WindowHideOption {}
export interface WindowCloseOption {}
export interface WindowSetOptionsOption {
  Bounds?: WindowBounds
  MinWidth?: number
  MinHeight?: number
  Width?: number
  Height?: number
  Anchor?: WindowAnchor
  OffsetX?: number
  OffsetY?: number
  Topmost?: boolean
  CloseOnBlur?: boolean
}
export interface WindowContentSetOption {
  Content: WindowContent
}
/** Replace a WoxView tree while retaining its document and keyed controls. */
export interface WindowContentUpdateOption {
  Data: string
  DocumentID?: string
  /** Increasing per-document sequence; use nonnegative safe integers. Zero leaves updates unsequenced. */
  Sequence?: number
}
export type WindowContentCommand = "focus" | "scrollTo" | "selectAll"
/** Queue a local operation on a document-wide unique node key. Deferred failures emit an error event. */
export interface WindowContentCommandOption {
  DocumentID?: string
  Command: WindowContentCommand
  Key: string
}
export interface WindowShowResult extends WindowResult {}
export interface WindowHideResult extends WindowResult {}
export interface WindowCloseResult extends WindowResult {}
export interface WindowSetOptionsResult extends WindowResult {}
export interface WindowContentSetResult extends WindowResult {}
export interface WindowContentUpdateResult extends WindowResult {}
export interface WindowContentCommandResult extends WindowResult {}
export interface PluginWindowContent {
  Set(ctx: Context, option: WindowContentSetOption): Promise<WindowContentSetResult>
  Update(ctx: Context, option: WindowContentUpdateOption): Promise<WindowContentUpdateResult>
  Command(ctx: Context, option: WindowContentCommandOption): Promise<WindowContentCommandResult>
}
export interface PluginWindow {
  readonly ID: string
  readonly Content: PluginWindowContent
  Show(ctx: Context, option: WindowShowOption): Promise<WindowShowResult>
  Hide(ctx: Context, option: WindowHideOption): Promise<WindowHideResult>
  Close(ctx: Context, option: WindowCloseOption): Promise<WindowCloseResult>
  GetBounds(ctx: Context, option: WindowGetBoundsOption): Promise<WindowGetBoundsResult>
  SaveFile(ctx: Context, option: WindowSaveFileOption): Promise<WindowSaveFileResult>
  SetOptions(ctx: Context, option: WindowSetOptionsOption): Promise<WindowSetOptionsResult>
}

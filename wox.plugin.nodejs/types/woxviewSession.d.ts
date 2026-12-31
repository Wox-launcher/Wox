import type { CreateWindowOption } from "./window.js"
import type { WoxPreview } from "./index.js"
import type { WoxViewButtonProps, WoxViewColumnProps, WoxViewHandler, WoxViewLoadingProps, WoxViewNode, WoxViewSpanNode, WoxViewTextProps } from "./woxview.js"

export type WoxViewCallback = (...args: any[]) => void | Promise<void>
export type WoxViewInteractive<T> = T extends WoxViewHandler
  ? WoxViewCallback
  : T extends Array<infer Item>
    ? Array<WoxViewInteractive<Item>>
    : T extends object
      ? { [Key in keyof T]: WoxViewInteractive<T[Key]> }
      : T
export type WoxViewElement = WoxViewInteractive<WoxViewNode>
export type WoxViewElementOf<T extends WoxViewNode["type"] | "span"> = WoxViewInteractive<Extract<WoxViewNode | WoxViewSpanNode, { type: T }>>
export interface CreateWoxViewOption {
  render: (session: WoxViewSession) => WoxViewElement
  onError: (error: Error) => void
}
/** Hooks belong to one preview session. Abort the signal's work when the preview hides. */
export interface WoxViewPreviewOption {
  onShow?: (signal: AbortSignal) => void
  onHide?: () => void
  onDispose?: () => void
}
export declare class WoxViewSession {
  invalidate(): void
}
export interface SettingPageOption {
  /** Subscribe after mounting. The returned cleanup runs on page disposal. */
  onMount?: (session: WoxViewSession) => void | (() => void)
}
export interface SettingPage {
  readonly data: string
  mount(publish: (data: string) => Promise<boolean>): void
  dispatch(event: import("./woxview.js").WoxViewEventData): Promise<void>
  dispose(): void
}
export declare class WoxView {
  asSettingPage(option?: SettingPageOption): SettingPage
  asWindow(): Pick<CreateWindowOption, "Content" | "OnEvent">
  asPreview(option?: WoxViewPreviewOption): WoxPreview
}
export declare function createWoxView(option: CreateWoxViewOption): WoxView
export declare function woxViewNode<T extends WoxViewNode["type"] | "span">(
  type: T,
  props?: WoxViewElementOf<T>["props"],
  children?: WoxViewElementOf<T>["children"],
  key?: string
): WoxViewElementOf<T>
export declare function Column(option: WoxViewInteractive<WoxViewColumnProps> & { children?: WoxViewElement[]; key?: string }): WoxViewElementOf<"column">
export declare function Text(option: WoxViewInteractive<WoxViewTextProps> & { key?: string }): WoxViewElementOf<"text">
export declare function Loading(option?: WoxViewInteractive<WoxViewLoadingProps> & { key?: string }): WoxViewElementOf<"loading">
export declare function Button(option: WoxViewInteractive<WoxViewButtonProps> & { key?: string }): WoxViewElementOf<"button">

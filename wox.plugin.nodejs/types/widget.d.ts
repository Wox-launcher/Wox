import type { WoxViewNode, WoxViewStyle } from "./woxview.js"
import type { PluginSettingDefinitionItem } from "./setting.js"

export type WidgetTemplate = "stats" | "gauges" | "charts" | "list" | "status" | "timer" | "media"
export interface WidgetDeclaration {
  Id: string
  Name: string
  Description?: string
  Icon?: string
  Template: WidgetTemplate
  /** Optional list header text, localized like Name. */
  Title?: string
  /** Optional Wox image for the list header. Omit both header fields for a compact list. */
  TitleIcon?: string
  /** Static examples for the stats and gauges catalog thumbnails. Wox displays up to two. */
  PreviewMetrics?: WidgetMetric[]
  RefreshIntervalSeconds?: number
  SupportedOS?: string[]
  SettingDefinitions?: PluginSettingDefinitionItem[]
}
export interface WidgetRequest { InstanceId: string; WidgetId: string; Settings: Record<string, string> }
export interface GetWidgetSnapshotsOption {
  Reason: "open" | "interval" | "background" | "manual"
  Instances: WidgetRequest[]
}
export interface WidgetMetric { Label?: string; Value?: string; Unit?: string; Fraction?: number; Style?: "ring" | "dial" }
export interface WidgetClock { ElapsedMs: number; DurationMs?: number; ObservedAtMs?: number; Running?: boolean; Countdown?: boolean }
export interface WidgetAction { Id: string; Title: string; ToolbarTitle?: string; SearchAliases?: string[] }
export interface WidgetItem { Id: string; Title: string; Subtitle?: string; Icon?: string; Accessory?: string; ActionId?: string }
export interface WidgetMedia {
  Title: string; Subtitle?: string; Cover?: string; Position?: WidgetClock
  PlayPauseActionId?: string; PreviousActionId?: string; NextActionId?: string
}
type WidgetChartData<T extends { type: string; props: object }> = T extends unknown
  ? { type: T["type"]; props: Pick<T["props"], Extract<keyof T["props"], "values" | "points" | "pointLabels" | "pointRadii" | "label" | "chart">> & { style?: Pick<WoxViewStyle, "color"> } }
  : never
export type WidgetChart = WidgetChartData<Extract<WoxViewNode, { type: "line-chart" | "bar-chart" | "scatter-chart" | "pie-chart" }>>
export interface WidgetTextSpan { Text: string; Tone?: "neutral" | "positive" | "negative" }
export interface WidgetChartPage {
  Chart: WidgetChart
  Title?: string
  TitleIcon?: string
  TitleAccessory?: WidgetTextSpan[]
  ActionId?: string
}
export interface WidgetSnapshot {
  InstanceId: string
  /** Unix milliseconds of the source data update. Stats and gauges display its relative age. */
  UpdatedAtMs?: number
  Title?: string
  /** Instance artwork and right-aligned readings for a charts header. */
  TitleIcon?: string
  TitleAccessory?: WidgetTextSpan[]
  Stats?: WidgetMetric[]
  Gauges?: WidgetMetric[]
  Chart?: WidgetChart
  Charts?: WidgetChart[]
  /** One full-width chart per page, in display order. */
  ChartPages?: WidgetChartPage[]
  ListLayout?: "rows" | "tiles"
  Items?: WidgetItem[]
  Status?: { Title: string; Description?: string }
  Timer?: WidgetClock
  Media?: WidgetMedia
  Actions?: WidgetAction[]
  Error?: string
}
export interface GetWidgetSnapshotsResult { Snapshots: WidgetSnapshot[] }
export interface RunWidgetActionOption extends WidgetRequest { ActionId: string }
export interface RunWidgetActionResult { Success: boolean }

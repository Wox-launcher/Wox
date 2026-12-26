import type { WoxViewColor, WoxViewNode, WoxViewStyle } from "./woxview.js"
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
  /** Hide item numbers on the selected card while keeping the keyboard shortcuts active. */
  HideShortcutBadges?: boolean
  /** Static examples for the stats and gauges catalog thumbnails. Wox displays up to two. */
  PreviewMetrics?: WidgetMetric[]
  RefreshIntervalSeconds?: number
  SupportedOS?: string[]
  SettingDefinitions?: PluginSettingDefinitionItem[]
}
export interface WidgetRequest {
  InstanceId: string
  WidgetId: string
  /** Card share of the twelve-column row (3..12). */
  Width?: number
  Settings: Record<string, string>
}
export interface GetWidgetSnapshotsOption {
  Reason: "open" | "interval" | "background" | "manual" | "resize"
  Instances: WidgetRequest[]
}
export interface RefreshWidget extends WidgetRequest {
  Surface: "homepage" | "desktop"
  Reason: GetWidgetSnapshotsOption["Reason"]
}
export interface RefreshOption {
  /** Present only when an authorized schedule is due. */
  Scheduled?: boolean
  Widgets: RefreshWidget[]
  /** Reuse this batch's data only. Omit a card if more input is needed. */
  Candidates: RefreshWidget[]
}
export interface RefreshResult { Snapshots: WidgetSnapshot[] }
export interface WidgetMetric {
  Id?: string
  Label?: string
  Value?: string
  Unit?: string
  Accessories?: WidgetTextSpan[]
  Fraction?: number
  Style?: "ring" | "dial"
  Subtitle?: string
  Icon?: string
  IconTint?: WoxViewColor
  Color?: WoxViewColor
  IsStale?: boolean
  Tooltip?: string
  ActionIds?: string[]
}
export interface WidgetClock { ElapsedMs: number; DurationMs?: number; ObservedAtMs?: number; Running?: boolean; Countdown?: boolean }
export interface WidgetTimer extends Partial<WidgetClock> {
  EndsAtMs?: number
  StartedAtMs?: number
  PausedAtMs?: number
  Subtitle?: string
  Color?: WoxViewColor
}
export interface WidgetEmptyState { Title: string; Subtitle?: string; Icon?: string; IconTint?: WoxViewColor }
export interface WidgetAction { Id: string; Title: string; ToolbarTitle?: string; SearchAliases?: string[] }
export interface WidgetItem {
  Id?: string
  Title: string
  Subtitle?: string
  SubtitleColor?: WoxViewColor
  Icon?: string
  IconTint?: WoxViewColor
  IconTooltip?: string
  Accessory?: string
  Accessories?: WidgetTextSpan[]
  ActionId?: string
  ActionIds?: string[]
}
export interface WidgetMedia {
  Title: string; Subtitle?: string; Cover?: string; AppIcon?: string; Position?: WidgetClock | WidgetTimer
  PlayPauseActionId?: string; PreviousActionId?: string; NextActionId?: string
}
type WidgetChartData<T extends { type: string; props: object }> = T extends unknown
  ? { type: T["type"]; props: Pick<T["props"], Extract<keyof T["props"], "values" | "points" | "pointLabels" | "pointRadii" | "label" | "chart">> & { style?: Pick<WoxViewStyle, "color"> } }
  : never
export interface WidgetTimedPoint { Time: number; Value: number | null }
export type WidgetLineSeries = {
  Color?: WoxViewColor
  Min?: number
  Max?: number
  ReferenceLine?: number
} & ({ Values: (number | null)[] } | { Points: WidgetTimedPoint[]; Start?: number; End?: number })
export type WidgetChart = {
  Id?: string
  Title?: string
  Accessories?: WidgetTextSpan[]
  ActionIds?: string[]
} & ({ type: "line-chart"; Series: WidgetLineSeries } | WidgetChartData<Extract<WoxViewNode, { type: "line-chart" | "bar-chart" | "scatter-chart" | "pie-chart" }>>)
export interface WidgetTextSpan { Text?: string; Icon?: string; IconTint?: WoxViewColor; Color?: WoxViewColor; Tooltip?: string; Tone?: "neutral" | "positive" | "negative" }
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
  EmptyState?: WidgetEmptyState
  CardActionIds?: string[]
  GaugeStyle?: "ring" | "dial"
  Title?: string
  /** Instance artwork for a stats, gauges or charts header. */
  TitleIcon?: string
  /** Right-aligned readings for a charts header. */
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
  Timer?: WidgetTimer
  Media?: WidgetMedia
  Actions?: WidgetAction[]
  Error?: string
}
export interface GetWidgetSnapshotsResult { Snapshots: WidgetSnapshot[] }
export interface RunWidgetActionOption extends WidgetRequest { ActionId: string }
export interface RunWidgetActionResult { Success: boolean }

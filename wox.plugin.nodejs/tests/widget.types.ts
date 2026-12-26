import type { WidgetSnapshot } from "../types/index.js"

export const idle: WidgetSnapshot = {
  InstanceId: "focus",
  EmptyState: { Title: "Ready?", Subtitle: "Start a session", Icon: "relative:inbox.svg", IconTint: "$textSecondary" },
  CardActionIds: ["start"],
  Actions: [{ Id: "start", Title: "Start" }]
}

export const active: WidgetSnapshot = {
  ...idle,
  Timer: { EndsAtMs: 12000, DurationMs: 12000, PausedAtMs: 2000, Color: { light: "$accent", dark: "#86efac" } }
}

export const readings: WidgetSnapshot = {
  InstanceId: "service",
  Charts: [{
    type: "line-chart",
    Title: "Latency",
    Accessories: [{ Icon: "emoji:⏱", Tooltip: "Response time" }],
    Series: { Points: [{ Time: 1000, Value: 21 }, { Time: 2000, Value: null }], ReferenceLine: 50 }
  }]
}

export const playback: WidgetSnapshot = { InstanceId: "track", Media: { Title: "Track", Position: { StartedAtMs: 1000 } } }

import type { Context, Plugin, RefreshProvider } from "../types/index.js"

// Existing scheduled handlers can be called refresh and return void.
declare const base: Plugin
export const legacy: Plugin & { refresh(ctx: Context): Promise<void> } = {
  ...base,
  async refresh() {}
}
export const unified: Plugin & RefreshProvider = {
  ...base,
  async refresh(_ctx, option) {
    return { Snapshots: option.Widgets.map(({ InstanceId }) => ({ InstanceId })) }
  }
}

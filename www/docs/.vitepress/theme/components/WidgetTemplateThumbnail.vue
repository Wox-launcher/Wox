<script setup lang="ts">
import { computed } from "vue";

type WidgetTemplate = "stats" | "gauges" | "charts" | "list" | "status" | "timer" | "media";

const props = defineProps<{
  template?: string;
}>();

const supportedTemplates = new Set<WidgetTemplate>(["stats", "gauges", "charts", "list", "status", "timer", "media"]);

const normalizedTemplate = computed<WidgetTemplate | null>(() => {
  const value = String(props.template || "")
    .trim()
    .toLowerCase() as WidgetTemplate;
  return supportedTemplates.has(value) ? value : null;
});

// Exact 18-level sparkline series from wox.core/ui/launcher/view/widget_thumbnail.go.
const sparklinePoints = [5, 2, 4, 3, 7, 6, 8, 5, 6, 3, 5, 2, 4, 1, 3, 2, 4, 2]
  .map((level, index) => {
    const x = 7 + (index * 90) / 17;
    const y = 14 + level * 1.9;
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  })
  .join(" ");

const gaugeRadius = 7;
const gaugeCircumference = 2 * Math.PI * gaugeRadius;
const gauge25Offset = gaugeCircumference * (1 - 0.25);
const gauge70Offset = gaugeCircumference * (1 - 0.7);
</script>

<template>
  <svg
    v-if="normalizedTemplate"
    class="widget-template-thumb"
    :data-widget-template="normalizedTemplate"
    width="104"
    height="40"
    viewBox="0 0 104 40"
    fill="none"
    aria-hidden="true"
  >
    <rect x="0.5" y="0.5" width="103" height="39" rx="6" class="thumb-frame" />

    <!-- List -->
    <g v-if="normalizedTemplate === 'list'">
      <rect x="8" y="8.5" width="5" height="5" rx="1" class="thumb-muted" />
      <rect x="17" y="9.5" width="54" height="3" rx="1" class="thumb-ink" />
      <rect x="8" y="17.5" width="5" height="5" rx="1" class="thumb-muted" />
      <rect x="17" y="18.5" width="42" height="3" rx="1" class="thumb-ink" />
      <rect x="8" y="26.5" width="5" height="5" rx="1" class="thumb-muted" />
      <rect x="17" y="27.5" width="49" height="3" rx="1" class="thumb-ink" />
    </g>

    <!-- Stats -->
    <g v-else-if="normalizedTemplate === 'stats'">
      <text x="27" y="24" text-anchor="middle" class="thumb-metric">24.8</text>
      <text x="77" y="24" text-anchor="middle" class="thumb-metric">96.2</text>
    </g>

    <!-- Gauges -->
    <g v-else-if="normalizedTemplate === 'gauges'">
      <text x="10" y="23.5" class="thumb-gauge-label">25%</text>
      <circle cx="40" cy="20" :r="gaugeRadius" class="thumb-ring-track" stroke-width="2.2" />
      <circle
        cx="40"
        cy="20"
        :r="gaugeRadius"
        class="thumb-ring-fill"
        stroke-width="2.2"
        stroke-linecap="round"
        :stroke-dasharray="gaugeCircumference"
        :stroke-dashoffset="gauge25Offset"
        transform="rotate(-90 40 20)"
      />

      <text x="58" y="23.5" class="thumb-gauge-label">70%</text>
      <circle cx="88" cy="20" :r="gaugeRadius" class="thumb-ring-track" stroke-width="2.2" />
      <circle
        cx="88"
        cy="20"
        :r="gaugeRadius"
        class="thumb-ring-fill"
        stroke-width="2.2"
        stroke-linecap="round"
        :stroke-dasharray="gaugeCircumference"
        :stroke-dashoffset="gauge70Offset"
        transform="rotate(-90 88 20)"
      />
    </g>

    <!-- Charts -->
    <g v-else-if="normalizedTemplate === 'charts'">
      <rect x="7" y="7" width="22" height="3" rx="1" class="thumb-muted" />
      <rect x="81" y="7" width="16" height="3" rx="1" class="thumb-ink" />
      <polyline :points="sparklinePoints" class="thumb-sparkline" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
    </g>

    <!-- Status -->
    <g v-else-if="normalizedTemplate === 'status'">
      <rect x="7" y="10.5" width="38" height="5" rx="1" class="thumb-ink" />
      <rect x="7" y="19.5" width="79" height="3" rx="1" class="thumb-muted" />
      <rect x="7" y="26.5" width="55" height="3" rx="1" class="thumb-muted" />
    </g>

    <!-- Timer -->
    <g v-else-if="normalizedTemplate === 'timer'">
      <rect x="8" y="10" width="26" height="3" rx="1" class="thumb-muted" />
      <text x="8" y="28.5" class="thumb-timer">00:24:18</text>
    </g>

    <!-- Media -->
    <g v-else-if="normalizedTemplate === 'media'">
      <rect x="7" y="7" width="16" height="16" rx="2" class="thumb-muted" />
      <rect x="27" y="10" width="24" height="3" rx="1" class="thumb-ink" />
      <rect x="27" y="16" width="17" height="2" rx="1" class="thumb-muted" />

      <!-- Transport: previous, play, next -->
      <rect x="69" y="12" width="1.2" height="6" rx="0.5" class="thumb-muted" />
      <path d="M75.5 12v6L71 15l4.5-3Z" class="thumb-muted" />
      <path d="M79.5 10.5v9l6.5-4.5-6.5-4.5Z" class="thumb-ink" />
      <path d="M89.5 12v6L94 15l-4.5-3Z" class="thumb-muted" />
      <rect x="94.8" y="12" width="1.2" height="6" rx="0.5" class="thumb-muted" />

      <!-- Progress bar -->
      <rect x="7" y="29" width="90" height="2" rx="1" class="thumb-track" />
      <rect x="7" y="29" width="34" height="2" rx="1" class="thumb-ink" />
    </g>
  </svg>
</template>

<style scoped>
.widget-template-thumb {
  display: block;
  width: 104px;
  height: 40px;
  color: var(--vp-c-text-2);
}

.thumb-frame {
  fill: color-mix(in srgb, var(--vp-c-bg-soft) 90%, transparent);
  stroke: color-mix(in srgb, var(--vp-c-divider) 85%, transparent);
}

.thumb-ink {
  fill: currentColor;
}

.thumb-muted {
  fill: currentColor;
  opacity: 0.45;
}

.thumb-track {
  fill: var(--vp-c-divider);
}

.thumb-ring-track {
  fill: none;
  stroke: var(--vp-c-divider);
}

.thumb-ring-fill {
  fill: none;
  stroke: currentColor;
}

.thumb-sparkline {
  fill: none;
  stroke: currentColor;
}

.thumb-metric {
  fill: currentColor;
  font-size: 11.5px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
  font-family: var(--vp-font-family-base);
}

.thumb-gauge-label {
  fill: currentColor;
  font-size: 9.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  font-family: var(--vp-font-family-base);
}

.thumb-timer {
  fill: currentColor;
  font-size: 12.5px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
  font-family: var(--vp-font-family-base);
}
</style>

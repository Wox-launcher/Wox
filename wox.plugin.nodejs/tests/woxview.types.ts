import type { WoxViewEventData, WoxViewTree } from "../types/index.js"

export const counter: WoxViewTree = {
  version: 1,
  root: {
    type: "column",
    children: [
      { type: "text", props: { text: "Count: 0" } },
      { type: "button", key: "increment", props: { label: "Add", onPress: { $handler: "increment" } } }
    ]
  }
}

export const event: WoxViewEventData = { Handler: "increment", Args: [], Key: "increment" }
export const stopwatch: WoxViewTree = { version: 1, root: { type: "timer", props: { direction: "up", format: "HH:MM:SS", elapsed: 1234, running: true, animate: true } } }
export const countdown: WoxViewTree = { version: 1, root: { type: "timer", props: { direction: "down", format: "MM:SS.SSS", duration: 1500000, elapsed: 120000, running: true, paused: false, playbackId: "focus-1", onComplete: { $handler: "done" } } } }
// @ts-expect-error Timer formats are explicit protocol values.
const badTimerFormat: WoxViewTree = { version: 1, root: { type: "timer", props: { format: "hh:mm" } } }
// @ts-expect-error Timer direction is not an arbitrary string.
const badTimerDirection: WoxViewTree = { version: 1, root: { type: "timer", props: { direction: "backwards" } } }
export const chart: WoxViewTree = { version: 1, root: { type: "line-chart", props: { values: [1, 2, 3], pointLabels: ["a", "b", "c"], label: "Price", inputRegion: true, chart: { showGrid: true, yAxis: "right", gridLines: 5, fill: true, tooltipPosition: "floating", hover: false, valueDecimals: 2 } } } }
export const bar: WoxViewTree = { version: 1, root: { type: "bar-chart", props: { values: [-2, 4], pointLabels: ["cost", "profit"], chart: { showGrid: true, barWidth: .7, colors: ["$error", "$accent"] } } } }
export const pie: WoxViewTree = { version: 1, root: { type: "pie-chart", props: { values: [2, 1], chart: { innerRadius: .5, tooltipPosition: "floating" } } } }
export const scatter: WoxViewTree = { version: 1, root: { type: "scatter-chart", props: { points: [{ x: 2, y: -1, label: "A" }], chart: { showXAxis: true, pointRadius: 4, xValueSuffix: " h" } } } }
// @ts-expect-error Scatter observations require both coordinates.
const badScatter: WoxViewTree = { version: 1, root: { type: "scatter-chart", props: { points: [{ x: 2 }] } } }
// @ts-expect-error A line chart requires values.
const badChart: WoxViewTree = { version: 1, root: { type: "line-chart", props: {} } }
export const marker: WoxViewTree = {
  version: 1,
  root: { type: "path", props: { path: [{ op: "M", values: [0, 0] }, { op: "L", values: [1, 0] }, { op: "L", values: [0, 1] }, { op: "Z" }] } }
}
// @ts-expect-error Static paths require an outline.
const badPath: WoxViewTree = { version: 1, root: { type: "path", props: {} } }
export const morph: WoxViewTree = {
  version: 1,
  root: { type: "morph-path", key: "shape", props: {
    keyframes: [
      { at: 0, path: [{ op: "M", values: [0, 0] }, { op: "C", values: [0, 1, 1, 1, 1, 0] }, { op: "Z" }] },
      { at: 1, path: [{ op: "M", values: [0, 0] }, { op: "C", values: [0, .5, 1, .5, 1, 0] }, { op: "Z" }] }
    ],
    timeline: {
      duration: 500,
      motionPath: { points: [{}, { x: 20, y: 8 }, { xPercent: 50 }], orientToPath: true, paced: true },
      keyframes: [{ at: 0, progress: 0, pathProgress: 1 }, { at: 500, progress: 1, pathProgress: 0 }]
    },
    progress: 1, duration: 200, curve: "easeInOut", style: { width: 40, height: 20, color: "$accent" }
  } }
}
export const leaf: WoxViewTree = {
  version: 1,
  root: { type: "path-deform", props: {
    layers: [{ color: "$accent", path: [{ op: "M", values: [0, 0.5] }, { op: "Q", values: [0.5, 0.1, 1, 0.5] }] }],
    keyframes: [
      { at: 0, points: [{ x: 0.1, y: 0.5 }, { x: 0.9, y: 0.5 }] },
      { at: 1, points: [{ x: 0.1, y: 0.5 }, { x: 0.9, y: 0.2 }] }
    ],
    timeline: { duration: 800, keyframes: [{ at: 0, progress: 0 }, { at: 800, progress: 1 }] }
  } }
}
// @ts-expect-error A spine requires at least one authored layer.
const missingLayers: WoxViewTree = { version: 1, root: { type: "path-deform", props: { keyframes: [] } } }
// @ts-expect-error Path morphs require keyframes.
const badMorph: WoxViewTree = { version: 1, root: { type: "morph-path", props: {} } }
// @ts-expect-error Callback functions are not part of the wire protocol.
const badHandler: WoxViewTree = { version: 1, root: { type: "button", props: { onPress: () => {} } } }
// @ts-expect-error Grid nodes require props with a column count.
const badGrid: WoxViewTree = { version: 1, root: { type: "grid" } }
// @ts-expect-error Leaf nodes cannot contain child nodes.
const badChildren: WoxViewTree = { version: 1, root: { type: "button", children: [{ type: "text" }] } }
// @ts-expect-error Image nodes need either an icon or a source.
const badImage: WoxViewTree = { version: 1, root: { type: "image", props: {} } }
void [badHandler, badGrid, badChildren, badImage, badMorph, badChart]

export const gauge: WoxViewTree = {
  version: 1,
  root: {
    type: "drawing",
    props: {
      width: 100, height: 60,
      symbols: [{ name: "tick", width: 6, height: 6, items: [{ kind: "circle", x: 3, y: 3, radius: 2 }] }],
      items: [
        { kind: "rects", fill: "#3678ad", rects: [0, 4, 2, 4, 3, 1, 2, 7] },
        { kind: "grain", fill: "#66331122", grain: { count: 96, width: 0.5, seed: 21, angle: 42, spread: 12, length: 2 } },
        { kind: "arc", x: 50, y: 50, radius: 40, start: 180, sweep: 135, stroke: { color: "$accent", width: 6, cap: "round" } },
        { kind: "use", symbol: "tick", x: 47, y: 47, tint: "#ffffff" }
      ]
    }
  }
}
// @ts-expect-error A circular arc requires a sweep angle.
const invalidArc: WoxViewTree = { version: 1, root: { type: "drawing", props: { width: 8, height: 8, items: [{ kind: "arc", radius: 4 }] } } }

---
name: wox-visual-style
description: Design, implement, refactor, or review Wox's portable Go UI under wox.core/ui. Use for visual hierarchy, typography, color, icons, spacing, alignment, sizing, responsive layouts, interaction states, accessibility, and consistency across Settings, dialogs, forms, tables, catalogs, Launcher, homepage widgets, Action Panel, and previews. Use when deciding whether styling belongs in a shared control or a view.
---

# Wox Visual Style

Read the [shared visual rules](references/visual-style-guide.md) and the modules relevant to the task. Use production code and tests to identify deviations. Keep shared principles in the guide and maintain each specific rule in its owning module. Keep feature-specific decisions in the owning code, tests, or documentation.

## Choose the relevant modules

| When working on | Read |
| --- | --- |
| Settings pages, page headers, groups, fields, spacing, dashboards | [Settings](references/settings.md) |
| Plugin and theme lists, search, dividers, detail panes | [Catalogs](references/catalogs.md) |
| Ordinary controls, form fields, dialogs, onboarding management | [Controls and dialogs](references/controls-and-dialogs.md) |
| Settings grids, headings, descriptions, actions, empty states | [Tables](references/tables.md) |
| Keycaps, shortcuts, recording feedback, platform symbols | [Hotkeys](references/hotkeys.md) |
| Launcher query, results, grid, toolbar, previews | [Launcher](references/launcher.md) |
| Action Panel rows, selection, icons, search | [Action Panel](references/action-panel.md) |
| Homepage widget cards, metadata, charts, update age | [Homepage widgets](references/homepage-widgets.md) |

Follow cross-links only for affected surfaces. Combine modules for changes spanning surfaces. For AI table spacing, read Settings and Tables. For a shortcut recorder in a table, include Hotkeys. For widget management use Settings, and add Homepage widgets when changing the cards themselves.

Before refactors, also read `AGENTS.md`, `README.md`, `Wox.code-workspace`, and `wox.core/ui/README.md`.

## Establish the context

1. Identify the user's task, the first thing they need to see, and the action they need to reach.
2. Classify the surface as ordinary controls, Launcher, Action Panel, or platform-owned UI. Check the applicable size, density, and theme rules.
3. Inspect the shared control, its tests, and the relevant theme and typography definitions. Trace other uses, including previews and demos. When auditing, distinguish current behavior from intended behavior.

## Review the design

Use these questions before choosing a layout and again when reviewing the result.

- **Hierarchy** — What draws the eye first? Which competing details can be quieted or removed?
- **Space** — What gives way first when width or height runs out? Can users still distinguish items, reach the main action, and recover the full content?
- **Alignment** — Do related elements read as a group? Do text and symbols look aligned while controls remain easy to target?
- **Stability** — Can users move through states by keyboard or pointer without losing their place or shifting nearby targets?
- **Consistency** — Do equivalent controls, previews, and demos convey the same hierarchy and states?

For review-only requests, report concrete issues, their impact, the owning layer, and the recommended fix. Leave files unchanged.

## Implement at the owning layer

- Reuse shared controls and semantic styles. Keep page-specific layout decisions in the view.
- Share metrics where elements must stay in sync. Keep Launcher and Action Panel geometry independent of ordinary control defaults.
- Keep mutable interaction state below `launcher.App` and preserve `widget.Boundary.Build` purity.
- Preserve values, callbacks, focus order, IME ownership, keyboard activation, scrolling, and window lifecycle unless the request changes them.

## Verify visible changes offscreen

For every user-visible Wox UI change, generate and inspect previews before delivery, even when the user did not request screenshots. This applies to visible changes from shared controls, themes, icons, text, and state logic as well as view code.

1. Exercise the changed production widget tree or paint function in its surrounding layout. Use synthetic data and deterministic state. Reuse an existing preview harness when possible. For a one-off preview, inject a temporary same-package Go test with `go test -overlay`. Keep temporary tests and PNGs outside the checkout. Keep reusable regression tests with the owning feature.
2. Use [RenderOffscreen](../../../wox.core/ui/runtime/drawing.go) with physical bitmap dimensions of `ceil(logicalSize × scale)` on each axis. Pass the scale separately and keep layout bounds in logical units. Render at 1× and 2×, adding fractional scales when rounding or DPI matters. Use the callback's window for font measurement and its display list for painting. [RenderThemePreview](../../../wox.core/ui/launcher/theme_preview.go) illustrates the pattern.
3. Cover the default state and each changed state, including affected secondary menus. Exercise relevant themes, backgrounds, long translations, and constrained sizes. For transitions, capture a timed sequence. For preview/export parity, also check output from the actual export path.
4. Encode the pixels as PNG and open the images at native resolution. Check alignment, legibility, clipping, contrast, and movement between states against the request or approved design. Fix defects and repeat with the final code. A passing test or a separately drawn mockup cannot establish visual correctness.
5. Embed a representative final preview in the reply and link the full-resolution renders. A labeled comparison sheet works well for multiple states. Identify the platform, scales, and states inspected. If offscreen rendering is unavailable or misses a native surface, explain the concrete gap, verify what is possible, and label any substitute evidence.

## Validate proportionally

1. Check affected states and transitions with long or translated text, constrained space, relevant densities, and supported appearances. Compare affected previews with the live design.
2. Add focused tests for changed layout, states, semantics, and isolation between surfaces. Format changed Go files with `gofmt` and run the affected component and view tests from `wox.core`.
3. For shared controls, widget changes, or broad Launcher changes, run `GOCACHE=/tmp/wox-go-cache make test-go-ui-unit` from the repository root.
4. Run the applicable module checks. Review the diff for duplicated styling and unintended changes to other surfaces.

Offscreen previews supplement focused tests. Real window placement, focus, pointer routing, OS compositing, and mixed-display transitions require live verification to claim coverage. Use targeted runtime checks for those behaviors when authorized. Ask before launching Wox unless already authorized. Routine offscreen checks do not require launching Wox.

Report the affected surface and size tier, ownership, states covered, deviations found or fixed, checks run, and whether validation included a runtime comparison.

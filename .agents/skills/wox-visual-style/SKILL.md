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

## Validate proportionally

1. Check affected states and transitions with long or translated text, constrained space, relevant densities, and supported appearances. Compare affected previews with the live design.
2. Add focused tests for changed layout, states, semantics, and isolation between surfaces. Format changed Go files with `gofmt` and run the affected component and view tests from `wox.core`.
3. For shared controls, widget changes, or broad Launcher changes, run `GOCACHE=/tmp/wox-go-cache make test-go-ui-unit` from the repository root.
4. Run the applicable module checks. Review the diff for duplicated styling and unintended changes to other surfaces.

Start with source inspection. Use serial screenshots when font metrics, DPI, animation, clipping, compositing, native focus, or platform rendering remain uncertain. Ask before launching Wox unless already authorized.

Report the affected surface and size tier, ownership, states covered, deviations found or fixed, checks run, and whether validation included a runtime comparison.

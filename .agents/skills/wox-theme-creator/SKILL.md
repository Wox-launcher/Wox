---
name: wox-theme-creator
description: Create, refine, convert, preview, install and debug Wox launcher themes, including schema v3 components, WoxView illustrations, motion and existing v1/v2 themes.
---

# Wox Theme Creator

Design for the thousandth use as carefully as the first impression. Preserve the user's preferred workflow and delivery location. Keep search, selection and keyboard hints easy to read throughout motion.

## Start with the requested change

- **Refinement.** Find the authored source, generator and current output. Identify what already works from the user's feedback. Capture a baseline with a fixed width, time and seed when motion is involved. Change only the requested behavior. Adding a rare jump should leave the ordinary swim intact. A request to remove a shadow should leave the trajectory and water effects intact. Regenerate from the maintained source and compare again.
- **New theme.** Give it a fresh UUID. Pick one focal point, a restrained palette and a complete still composition. Use ordinary theme properties for controls, then add the scene behind them. Respect a request for a static theme. Default to self-contained JSON with WoxView for illustrations. Preserve supplied assets when the user wants those pixels.
- **Compatibility.** Check the actual target parser and build. Author schema 3 on compatible builds. V3 WoxView requires a minimum of 2.5.5 or higher. Verify newer features such as Choose, Playback.Group, Playback.Target, Definitions, exterior clips and transforms on the target. Preserve existing identity, assets, translations, sparse overrides and schema unless conversion is requested. Never serialize resolved runtime defaults over the source.
- **Localization.** For new themes use inline I18n for ThemeName and Description. Supply en_US fallback and the intended locales, including zh_CN for Chinese users. Give each locale its own display name. Verify a language switch and fallback. Keep existing literal names on unrelated edits.
- **Window shape.** Keep native material and corners by default. Before authoring any window outline or radius, including explicit zero, read [window material and platform rules](references/window.md) and include the relevant limitations in delivery.

## Choose a reference by task

| Task | Read |
| --- | --- |
| V3 fields, effects, widgets, localizable metadata and parser locations | [Schema 3](references/schema-v3.md) |
| Illustration, occlusion, lifelike movement, timing or incremental refinements | [Scene design](references/design.md) |
| Typing, clearing, changing rows, random behavior and shared clocks | [Interaction and motion](references/interaction.md) |
| Drawing nodes, transforms, paths, particles, budgets, insets and playback | [WoxView](references/woxview.md) |
| PNG/JPEG packages, frame slicing and tiling | [Assets](references/assets.md) |
| Existing v1/v2 themes or conversions | [Legacy fields](references/schema-v2.md) |
| Native chrome, transparency, overrides and compatibility | [Window material](references/window.md) |
| Render, compare, diagnose, install and confirm | [Verification](references/verification.md) |

## Decide who owns each animation

An empty query can have no content, widgets, selected results, or widgets and results together. Test all four. A selection alone does not identify a search. On builds with [homepage states](references/woxview.md), use the actual content layout to choose the background. For a subject shared by homepage and search results, hide its background copy in HomeResults, HomeMixed and Searching, and run the selected-row copy on SelectionChanged. Check widget focus with results still present. Avoid time-limited masks for persistent visibility. If a subject belongs exclusively to search results, start its ResultItemActive rule on SearchStarted and use WhileVisible. Clear ends that run. Keep homepage artwork clear of transparent rows. Check that only one copy is visible during selection, composition, clear and replay.

Separate continuous scenery from input feedback. Preserve ambient motion that stays clear of the query. When a subject occupies typing space, hide it on the first input or IME frame and resume its paused pose on clear. Check the root timeline, state transition and event transform together. Avoid stacking a fade, scale and slide on every keystroke or selection.

A row-local WoxView restarts when the selected result changes. For a traveling subject, use a ResultItemActive Motion clip below content with SelectionChanged, Continue and WhileVisible. Keep the initial delay outside the repeat. Choose a route at a pass boundary. Test rapid changes in both directions and actual deselection. See the [runnable theme](examples/continuity.json) and [replay](examples/interaction.json).

## Finish at the appropriate level

1. Validate the authored JSON or package with Wox. For visual changes inspect the rendered result, including a narrow width and reduced motion. For behavior changes replay the relevant transitions. Compare the opening still, a moving pose and a loop boundary. Show a short representative preview when useful.
2. Preserve ThemeId for updates. Bump Version for an installable revision following the project's version policy. Deliver `<ThemeId>.json` for a portable scene or a .wox-theme with root theme.json and referenced assets. Resource packages are local-only on builds that skip them in Cloud Sync.
3. Follow the user's installation instructions. Previewing never installs. For a requested local update, verify the installed identity and version, preserve an unrelated active theme and distinguish installed, active and visibly reloaded. Report only checks actually performed. Do not publish to the store as part of local authoring.

Run helpers from this skill directory. Start with `python3 scripts/preview_wox_theme.py --help` and [verification](references/verification.md) for examples and fallback paths.

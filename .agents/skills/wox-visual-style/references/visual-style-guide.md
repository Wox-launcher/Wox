# Wox Go UI Visual Style Guide

Keep Wox compact, calm, and easy to scan. Make the current task obvious and keep supporting information easy to find. Apply these principles across features. Keep local values, exceptions, and implementation details with their owners.

## Visual hierarchy

- Guide attention to the current task. Reduce competing emphasis before adding more emphasis to the main content.
- Group related content with spacing and alignment. Add a surface, border, or shadow only when it clarifies a relationship or state.
- Balance type size, weight, and contrast. Keep secondary information legible without letting it compete with the content it describes.
- Reduce visual bulk while preserving readable spacing and comfortable interaction targets.

## Content and limited space

- Decide what users need to recognize, compare, and act on. Protect those details and the main action as space shrinks.
- Reduce decoration and optional hints first. Reflow or wrap related content before sacrificing essential information. Allow scrolling when content exceeds the available space.
- Choose familiar forms for the content and platform. When shortening text, preserve the parts that distinguish similar items. Keep the full value accessible and the underlying data and behavior intact.

## Homepage widgets

- Use Launcher density and theme geometry. Make the reading, trend, or item title easy to scan across adjacent cards. A single word or familiar abbreviation often identifies a card. Keep enough context to distinguish similar cards and leave fuller names in the catalog.
- Protect the primary content in each visible column. Remove repeated labels and optional trailing details before truncating titles or shrinking text. Keep meaningful status and signed changes visible. Check that separators disappear with omitted details and that chart hover does not repeat the heading.
- Treat Core update age as dense metadata. Use the shared `WidgetUpdateAgeFontSize` at Launcher density, subdued secondary text and a compact localized label. Keep the full header height available for hover. Preserve selected contrast. Give the full relative and local update time in a passive tooltip and accessible description. Keep both current during refresh without intercepting card actions.
- Core owns layout, truncation, selection and the age derived from `UpdatedAtMs` on stats and gauges. Plugins choose the meaning and priority of their titles and accessories. Never parse a plugin's display text to infer timestamps or discard business data.
- Review a four-card row, a wider card and a partially filled page. Check long translations, changes in digit count, hover and keyboard selection. Compare the preview and live hierarchy while preserving preview behavior.

## Scope and ownership

- Use ordinary controls for Settings, catalogs, dialogs, forms, tables, and onboarding management.
- Keep Launcher query, accessories, refinements, results, toolbar, and previews under launcher density and theme geometry. Respect the Action Panel's own density and geometry throughout the panel.
- Follow platform conventions for native window controls and dialogs.
- Keep Settings chrome on its fixed dark palette. Check Launcher in light and dark appearances. Preserve the theme being previewed.
- Share visual definitions across equivalent controls, live UI, previews, and demos. A smaller preview may change scale while preserving hierarchy and state cues.

Keep reusable appearance, geometry, states, and accessibility in `launcher/component`. Compose pages in `launcher/view` from immutable props and callbacks. Keep controller state outside cached builds and native rendering behind runtime capabilities.

## Control size and density

Use normal-density logical units for authored sizes. Scale text, line boxes, and containing controls together exactly once with `UiDensity` (compact 0.9, normal 1, comfortable 1.1, large 1.2). Default to normal when unspecified. Text drawn into a captured image follows the image's pixel scale.

| Ordinary tier | Height | Scope |
| --- | --- | --- |
| Compact | 28 | Dense table actions and genuinely constrained utility controls |
| Standard | 32 | Ordinary buttons, single-line fields, dropdowns, and icon buttons |
| Search | 40 | Page-level Settings and catalog search |

Default to Standard. Keep adjacent actions the same height and use style to distinguish importance. Center checkbox and switch visuals within their interaction frames. Expand rows for wrapped help or validation. Keep justified page exceptions local.

## Color and surfaces

- Use semantic theme roles for text, surfaces, selection, focus, status, and errors. Reserve status colors for meaningful states.
- Check contrast against the final background, including overlapping translucent surfaces. Pair color with text, shape, or other visible cues.
- Use secondary buttons for ordinary Settings actions, primary styling for the main action, and text styling for metadata links.

## Typography

Choose styles by semantic role. Share a definition when roles should evolve together. Use the configured application font and the normal-density bases in `launcher/component/typography.go`.

| Role | Size | Treatment |
| --- | --- | --- |
| Settings page title | 22 | Semibold |
| Body, label, value | 13 | Regular with semibold emphasis |
| Help and secondary text | 12 | Regular |
| Section label | 11 | Semibold, size 13 for scripts without case |
| Dense metadata | 10–11 | Regular or medium |
| Compact table status tag | 9 | Shared compact tag only |

Prefer a change in weight before adding a size. Set line height explicitly for wrapping text and accommodate taller fallback fonts. Use the same font metrics, geometry, scaling, and rounding for measurement and drawing.

## Spacing, alignment, and shape

- Align repeated controls by interaction frames and common centerlines. Use layout alignment for placement and padding for content insets.
- Respect text baselines. For standalone symbols, check the visible shape after geometric alignment. Resolve optical corrections in shared controls or rendering.
- Prefer a 4-unit spacing rhythm, thin borders, and restrained rounding. Preserve established optical spacing in shared controls.
- Author whole logical units for dimensions, padding, gaps, radii, borders, font sizes, and line heights. Alignment factors, ratios, animation, measured geometry, and DPI conversions may be fractional.

## Interaction states and accessibility

- Distinguish default, hover, pressed, selected, focused, and disabled states. Preserve selection during hover and keep focus visible over both.
- Keep targets and neighboring content stable through state changes. Reserve space for feedback and prevent duplicate actions during loading.
- Prevent activation and active hover feedback on disabled controls. Explain empty and error states, offer recovery where possible, and preserve input after validation failures.
- Give actions semantic roles, accessible labels, and keyboard equivalents. Match focus order to reading order and keep keyboard selection visible while scrolling.
- Trap focus in modal content and restore it on dismissal.

## Components, icons, and content

- Reuse shared `Wox*` controls. Keep page-specific pointer regions separate from reusable control behavior.
- Use `wox/common/icons` via `icons.Get`. Add a semantic catalog name before introducing a local asset. Pair unfamiliar icons with text and label icon-only actions accessibly.
- Mark adaptive SVG paints explicitly with `var(--wox-theme-icon-color)`. Preserve fixed colors and gradients. Never infer theme behavior from black or white paint or recolor an entire mixed-color icon.
- Preserve image aspect ratio and keep pixel snapping at the renderer boundary.

## Layout and platform behavior

- Adapt to available space. Keep a portable layout across platforms and isolate native window, font, IME, clipboard, dialog, and compositing behavior behind runtime capabilities.
- Distinguish logical units from physical pixels. Convert at platform boundaries and account for display scaling, mixed-DPI transitions, and negative desktop origins.
